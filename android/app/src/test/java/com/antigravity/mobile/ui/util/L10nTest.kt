
package com.antigravity.mobile.ui.util

import com.antigravity.mobile.ui.components.localizedBadgeText
import java.util.Locale
import org.junit.Test
import org.junit.Assert.*

class L10nTest {

    @Test
    fun testLanguageDetectionAndSwitch() {
        val originalLocale = Locale.getDefault()
        try {
            // 1. Follow system English
            L10n.setLanguagePreference("system")
            Locale.setDefault(Locale.US)
            assertTrue("US locale should be detected as English", L10n.isEnglish)
            assertEquals("Settings", "设置".loc)
            assertEquals("Device Pairing", "设备配对".loc)
            assertEquals("Conversations", "会话列表".loc)
            assertEquals("Send", "发送".loc)
            assertEquals("Stop", "停止".loc)
            assertEquals("Run Terminal Command", "运行终端命令".loc)

            // 2. Follow system Chinese
            Locale.setDefault(Locale.SIMPLIFIED_CHINESE)
            assertFalse("Chinese locale should not be detected as English", L10n.isEnglish)
            assertEquals("设置", "设置".loc)
            assertEquals("设备配对", "设备配对".loc)
            assertEquals("会话列表", "会话列表".loc)
            assertEquals("发送", "发送".loc)
            assertEquals("停止", "停止".loc)

            // 3. Force English even in Chinese locale
            L10n.setLanguagePreference("en")
            assertTrue("Forced English should be English", L10n.isEnglish)
            assertEquals("Settings", "设置".loc)

            // 4. Force Chinese even in English locale
            Locale.setDefault(Locale.US)
            L10n.setLanguagePreference("zh")
            assertFalse("Forced Chinese should not be English", L10n.isEnglish)
            assertEquals("设置", "设置".loc)
        } finally {
            Locale.setDefault(originalLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testPatternRules() {
        L10n.setLanguagePreference("en")
        assertEquals("5s ago", "5 秒前".loc)
        assertEquals("10m ago", "10 分钟前".loc)
        assertEquals("2h ago", "2 小时前".loc)
        assertEquals("3d ago", "3 天前".loc)
        assertEquals("12 files", "12 个文件".loc)
        assertEquals("4 workspaces", "4 个工作区".loc)
        assertEquals("3 sub-agents running", "3 个子代理运行中".loc)
        assertEquals("5 background tasks running (2 daemons)", "5 个后台任务运行中（2 个常驻）".loc)
        assertEquals("2 tasks running", "2 个任务正在执行".loc)
        assertEquals("7 tool calls", "7 次工具调用".loc)
        assertEquals("3 steps", "3 步骤".loc)
        assertEquals("4 turns", "4 轮".loc)
        assertEquals("3 matches", "3 处".loc)
        assertEquals("2/5 active", "2/5 活跃".loc)
        assertEquals("#42 Board", "#42 看板".loc)
        assertEquals("Report · Uploading", "Report · 上传中".loc)
        assertEquals("Live · 15 messages", "Live · 共 15 条消息".loc)
        assertEquals("[2 images included]", "[包含 2 张图片]".loc)
        assertEquals("retried 3 times", "已重试 3 次".loc)
        assertEquals("Attempt 1/3", "尝试 1/3".loc)
        assertEquals("Step 5", "第 5 步".loc)
        assertEquals("Turn 2", "第 2 轮".loc)
        assertEquals("Running step 4...", "正在执行第 4 步...".loc)
        assertEquals("Running background tasks (3)...", "正在执行后台任务 (3)...".loc)
        assertEquals("Executing: Run Terminal Command", "正在执行: Run Terminal Command".loc)
        assertEquals(
            "Used 0.3%, at or below the 5-Hour even-pace baseline (14.3%). Healthy remaining headroom.",
            "当前额度已消耗 0.3%，低于或符合 5-Hour时间匀速基准线 (14.3%)。剩余额度充足，无需担心断粮。".loc
        )
        assertEquals(
            "Used 45.0%, faster than the 7-Day even-pace baseline (20.0%). May run out before reset at current pace.",
            "当前额度已消耗 45.0%，快于 7-Day时间匀速基准线 (20.0%)。若保持此速率可能在周期结束前提前耗尽。".loc
        )
        assertEquals("5-Hour Even-Pace Remaining", "5-Hour匀速应剩 (游标位)".loc)
        assertEquals("5-Hour Even-Pace Used Baseline", "5-Hour匀速应耗基准".loc)

        L10n.setLanguagePreference("ja")
        assertEquals(
            "現在の消費は 0.3% で、5時間の均等基準ライン (14.3%) 以下です。残枠に十分な余裕があります。",
            "当前额度已消耗 0.3%，低于或符合 5時間时间匀速基准线 (14.3%)。剩余额度充足，无需担心断粮。".loc
        )
        assertEquals("5時間均等残枠の目安", "5時間匀速应剩 (游标位)".loc)
        assertEquals("5時間均等消費の基準", "5時間匀速应耗基准".loc)

        L10n.setLanguagePreference("system")
    }

    @Test
    fun testFormattedTemplatesAndTerminologyAlignment() {
        try {
            L10n.setLanguagePreference("en")
            assertEquals("System", "跟随系统".loc)
            assertEquals("Swarm", "蜂群协同".loc)
            assertEquals("Unpair", "解除配对".loc)
            assertEquals("Manage Tasks", "管理后台任务".loc)
            assertEquals("Schedule", "定时调度".loc)
            assertEquals("Offline", "未连接".loc)
            assertEquals("Deny", "拒绝".loc)
            assertEquals("Deny", "拒绝执行".loc)
            assertEquals("Approval", "待审批".loc)
            assertEquals("Switch workspace", "切换工作区".loc)
            assertEquals("3 of 5 done", "已完成 %1\$d/%2\$d".loc(3, 5))
            assertEquals("Failed to load messages: HTTP 502", "获取消息失败: HTTP %d".loc(502))
            assertEquals("File exceeds 20MB: demo.zip", "文件超过 %1\$dMB：%2\$s".loc(20, "demo.zip"))
            assertEquals("2 waiting on @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("Post", "发板".loc)
            assertEquals("Recents", "最近项目".loc)
            assertEquals("Scan", "文稿".loc)
            assertEquals("Allow Photos", "允许访问照片".loc)
            assertEquals("1 background task running (1 daemon)", "1 个后台任务运行中（1 个常驻）".loc)
            assertEquals("1 artifact", "1 个产物".loc)
            assertEquals("1 task running", "1 个任务正在执行".loc)
            assertEquals("1 chat", "1 个会话".loc)
            assertEquals("Retired", "已退役".loc)
            assertEquals("Swarm Session", "蜂群会话".loc)
            assertEquals("Waiting for build (3 tasks) to finish", "等待 %1\$s 等 %2\$d 项完成后出列".loc("build", 3))
            assertEquals("[Attachment: a.png (3 files)]", "[附件: %1\$s 等 %2\$d 个文件]".loc("a.png", 3))
            assertFalse("No iOS mention in Android album permission text", "未获得相册权限，请在系统设置中开启".loc.contains("iOS"))
            assertFalse("No iOS mention in Android alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("No iOS mention in Android photos permission prompt", "请在系统“设置”中允许 Multigravity 访问相册以保存图片。".loc.contains("iOS"))

            L10n.setLanguagePreference("ja")
            assertEquals("システム", "跟随系统".loc)
            assertEquals("スウォーム連携", "蜂群协同".loc)
            assertEquals("解除", "解除配对".loc)
            assertEquals("タスク管理", "管理后台任务".loc)
            assertEquals("スケジュール", "定时调度".loc)
            assertEquals("オフライン", "未连接".loc)
            assertEquals("拒否", "拒绝".loc)
            assertEquals("実行を拒否", "拒绝执行".loc)
            assertEquals("承認待ち", "待审批".loc)
            assertEquals("ワークスペースを切替", "切换工作区".loc)
            assertEquals("3/5 完了", "已完成 %1\$d/%2\$d".loc(3, 5))
            assertEquals("メッセージの取得に失敗しました: HTTP 502", "获取消息失败: HTTP %d".loc(502))
            assertEquals("ファイルが 20MB を超えています：demo.zip", "文件超过 %1\$dMB：%2\$s".loc(20, "demo.zip"))
            assertEquals("2 件が @verifier 待ち", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("最近の項目", "最近项目".loc)
            assertEquals("スキャン", "文稿".loc)
            assertEquals("写真を許可", "允许访问照片".loc)
            assertEquals("バックグラウンド", "转后台".loc)
            assertEquals("クイックメニュー", "长按快捷菜单".loc)
            assertEquals("終了", "已退役".loc)
            assertEquals("スウォームセッション", "蜂群会话".loc)
            assertEquals("[添付: a.png など 3 件]", "[附件: %1\$s 等 %2\$d 个文件]".loc("a.png", 3))
            assertFalse("No iOS mention in JA album permission text", "未获得相册权限，请在系统设置中开启".loc.contains("iOS"))
            assertFalse("No iOS mention in JA alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("No iOS mention in JA photos permission prompt", "请在系统“设置”中允许 Multigravity 访问相册以保存图片。".loc.contains("iOS"))

            L10n.setLanguagePreference("zh")
            assertEquals("获取消息失败: HTTP 502", "获取消息失败: HTTP %d".loc(502))
            assertEquals("文件超过 20MB：demo.zip", "文件超过 %1\$dMB：%2\$s".loc(20, "demo.zip"))
            assertEquals("2 项等待 @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
        } finally {
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testVoiceTroubleshootLocalizationAndPrompt() {
        val networkChecklistKey = "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）"
        val micChecklistKey = "**检查电脑麦克风**：系统麦克风权限已开启，默认录音设备正常且未被占用"
        try {
            L10n.setLanguagePreference("en")
            val enNet = networkChecklistKey.loc
            assertTrue("EN network hint should mention firewall/VPN/proxy", enNet.contains("firewall", ignoreCase = true))
            assertFalse("EN network hint should not mention TUN mode", enNet.contains("TUN"))
            assertFalse("EN mic hint should not hardcode Mac", micChecklistKey.loc.contains("Mac"))

            val enPrompt = VoiceCallManager.troubleshootPrompt(L10n.AppLang.EN)
            assertTrue("EN prompt should be English", enPrompt.contains("[Task]"))
            assertFalse("EN prompt should not mention Clash", enPrompt.contains("Clash"))
            assertFalse("EN prompt should not mention TUN", enPrompt.contains("TUN"))

            L10n.setLanguagePreference("ja")
            val jaNet = networkChecklistKey.loc
            assertTrue("JA network hint should mention firewall", jaNet.contains("ファイアウォール"))
            assertFalse("JA network hint should not mention TUN mode", jaNet.contains("TUN"))

            val jaPrompt = VoiceCallManager.troubleshootPrompt(L10n.AppLang.JA)
            assertTrue("JA prompt should be Japanese", jaPrompt.contains("【タスク】"))
            assertFalse("JA prompt should not mention Clash", jaPrompt.contains("Clash"))
            assertFalse("JA prompt should not mention TUN", jaPrompt.contains("TUN"))

            L10n.setLanguagePreference("zh")
            val zhPrompt = VoiceCallManager.troubleshootPrompt(L10n.AppLang.ZH)
            assertTrue("ZH prompt should be Chinese", zhPrompt.contains("【任务】"))
            assertTrue("ZH prompt should keep conditional proxy TUN guidance", zhPrompt.contains("TUN"))
        } finally {
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testEnglishFirstFallbackForMissingJapaneseAndOtherLocales() {
        // 1. Simulated missing Japanese key/pattern must fall back to English, never Chinese.
        val missingDictFallback = L10n.translateWithFallback(
            chinese = "设置",
            lang = L10n.AppLang.JA,
            jaDict = emptyMap(),
            jaRules = emptyList()
        )
        assertEquals("Settings", missingDictFallback)

        val missingPatternFallback = L10n.translateWithFallback(
            chinese = "3 分钟前",
            lang = L10n.AppLang.JA,
            jaDict = emptyMap(),
            jaRules = emptyList()
        )
        assertEquals("3m ago", missingPatternFallback)

        // 2. Supported system locales resolve to native AppLang; unsupported locales (e.g. French) resolve to English, never Chinese.
        val prevLocale = java.util.Locale.getDefault()
        try {
            L10n.setLanguagePreference("system")
            java.util.Locale.setDefault(java.util.Locale.KOREA)
            assertEquals(L10n.AppLang.KO, L10n.currentLang)
            assertTrue(L10n.isKorean)
            assertTrue(L10n.isKo())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("vi-VN"))
            assertEquals(L10n.AppLang.VI, L10n.currentLang)
            assertTrue(L10n.isVietnamese)
            assertTrue(L10n.isVi())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("pt-BR"))
            assertEquals(L10n.AppLang.PT_BR, L10n.currentLang)
            assertTrue(L10n.isPortugueseBR)
            assertTrue(L10n.isPtBR())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("ru-RU"))
            assertEquals(L10n.AppLang.RU, L10n.currentLang)
            assertTrue(L10n.isRussian)
            assertTrue(L10n.isRu())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("es-ES"))
            assertEquals(L10n.AppLang.ES, L10n.currentLang)
            assertTrue(L10n.isSpanish)
            assertTrue(L10n.isEs())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("es-MX"))
            assertEquals(L10n.AppLang.ES, L10n.currentLang)
            assertTrue(L10n.isEs())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("de-DE"))
            assertEquals(L10n.AppLang.DE, L10n.currentLang)
            assertTrue(L10n.isGerman)
            assertTrue(L10n.isDe())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("de-AT"))
            assertEquals(L10n.AppLang.DE, L10n.currentLang)
            assertTrue(L10n.isDe())

            java.util.Locale.setDefault(java.util.Locale.FRANCE)
            assertEquals(L10n.AppLang.FR, L10n.currentLang)
            assertTrue(L10n.isFrench)
            assertTrue(L10n.isFr())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("fr-CA"))
            assertEquals(L10n.AppLang.FR, L10n.currentLang)
            assertTrue(L10n.isFr())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("id-ID"))
            assertEquals(L10n.AppLang.ID, L10n.currentLang)
            assertTrue(L10n.isIndonesian)
            assertTrue(L10n.isId())

            @Suppress("DEPRECATION")
            java.util.Locale.setDefault(java.util.Locale("in", "ID"))
            assertEquals(L10n.AppLang.ID, L10n.currentLang)
            assertTrue(L10n.isIndonesian)
            assertTrue(L10n.isId())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("th-TH"))
            assertEquals(L10n.AppLang.TH, L10n.currentLang)
            assertTrue(L10n.isThai)
            assertTrue(L10n.isTh())

            java.util.Locale.setDefault(java.util.Locale.ITALY)
            assertEquals(L10n.AppLang.IT, L10n.currentLang)
            assertTrue(L10n.isItalian)
            assertTrue(L10n.isIt())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("it-CH"))
            assertEquals(L10n.AppLang.IT, L10n.currentLang)
            assertTrue(L10n.isIt())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("pl-PL"))
            assertEquals(L10n.AppLang.PL, L10n.currentLang)
            assertTrue(L10n.isPolish)
            assertTrue(L10n.isPl())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("ar-SA"))
            assertEquals(L10n.AppLang.AR, L10n.currentLang)
            assertTrue(L10n.isArabic)
            assertTrue(L10n.isAr())
            assertTrue(L10n.isRtl)

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("ar-EG"))
            assertEquals(L10n.AppLang.AR, L10n.currentLang)
            assertTrue(L10n.isAr())

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("uk-UA"))
            assertEquals(L10n.AppLang.UK, L10n.currentLang)
            assertTrue(L10n.isUkrainian)
            assertTrue(L10n.isUk())
            assertFalse(L10n.isRtl)

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("he-IL"))
            assertEquals(L10n.AppLang.HE, L10n.currentLang)
            assertTrue(L10n.isHebrew)
            assertTrue(L10n.isHe())
            assertTrue(L10n.isRtl)

            @Suppress("DEPRECATION")
            java.util.Locale.setDefault(java.util.Locale("iw", "IL"))
            assertEquals(L10n.AppLang.HE, L10n.currentLang)
            assertTrue(L10n.isHe())
            assertTrue(L10n.isRtl)

            java.util.Locale.setDefault(java.util.Locale.forLanguageTag("ms-MY"))
            assertEquals(L10n.AppLang.MS, L10n.currentLang)
            assertTrue(L10n.isMalay)
            assertTrue(L10n.isMs())
            assertFalse(L10n.isRtl)

            // Unsupported locale (e.g. Dutch) must fall back to English, never Chinese.
            @Suppress("DEPRECATION")
            java.util.Locale.setDefault(java.util.Locale("nl", "NL"))
            assertEquals(L10n.AppLang.EN, L10n.currentLang)
            assertFalse(L10n.isRtl)
            assertEquals("Settings", "设置".loc)

            // Preference normalization for legacy "in" / "in_ID" / "id-ID" / "fr-CA" / "th-TH" / "it-IT" / "pl-PL"
            L10n.setLanguagePreference("in")
            assertEquals("id", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.ID, L10n.currentLang)
            L10n.setLanguagePreference("in_ID")
            assertEquals("id", L10n.getLanguagePreference())
            L10n.setLanguagePreference("id-ID")
            assertEquals("id", L10n.getLanguagePreference())
            L10n.setLanguagePreference("fr-CA")
            assertEquals("fr", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.FR, L10n.currentLang)
            L10n.setLanguagePreference("th-TH")
            assertEquals("th", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.TH, L10n.currentLang)
            L10n.setLanguagePreference("it-IT")
            assertEquals("it", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.IT, L10n.currentLang)
            L10n.setLanguagePreference("it-CH")
            assertEquals("it", L10n.getLanguagePreference())
            L10n.setLanguagePreference("pl-PL")
            assertEquals("pl", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.PL, L10n.currentLang)
            L10n.setLanguagePreference("ar-SA")
            assertEquals("ar", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.AR, L10n.currentLang)
            L10n.setLanguagePreference("ar_EG")
            assertEquals("ar", L10n.getLanguagePreference())
            L10n.setLanguagePreference("arabic")
            assertEquals("ar", L10n.getLanguagePreference())
            L10n.setLanguagePreference("uk-UA")
            assertEquals("uk", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.UK, L10n.currentLang)
            L10n.setLanguagePreference("ukrainian")
            assertEquals("uk", L10n.getLanguagePreference())
            L10n.setLanguagePreference("he-IL")
            assertEquals("he", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.HE, L10n.currentLang)
            assertTrue(L10n.isRtl)
            L10n.setLanguagePreference("iw")
            assertEquals("he", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.HE, L10n.currentLang)
            L10n.setLanguagePreference("iw_IL")
            assertEquals("he", L10n.getLanguagePreference())
            L10n.setLanguagePreference("hebrew")
            assertEquals("he", L10n.getLanguagePreference())
            L10n.setLanguagePreference("ms-MY")
            assertEquals("ms", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.MS, L10n.currentLang)
            L10n.setLanguagePreference("malay")
            assertEquals("ms", L10n.getLanguagePreference())
            L10n.setLanguagePreference("bahasa melayu")
            assertEquals("ms", L10n.getLanguagePreference())
            L10n.setLanguagePreference("system")

            java.util.Locale.setDefault(java.util.Locale.JAPAN)
            assertEquals(L10n.AppLang.JA, L10n.currentLang)

            java.util.Locale.setDefault(java.util.Locale.SIMPLIFIED_CHINESE)
            assertEquals(L10n.AppLang.ZH, L10n.currentLang)
        } finally {
            java.util.Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testV128LocalizationAndSideQuestionParity() {
        val prevLocale = Locale.getDefault()
        try {
            L10n.setLanguagePreference("en")
            assertEquals("Offline", "未连接".loc)
            assertEquals("Auto Tightest", "自动最紧".loc)
            assertEquals("Context Breakdown", "上下文占用分布".loc)
            assertEquals("Compacted", "已压缩".loc)
            assertEquals("Viewing snapshot v3", "正在查看历史快照 v%d".loc(3))
            assertEquals("Viewing snapshot v4", "正在查看历史快照 v4".loc)
            assertEquals("Sign in to GitHub", "%s 登录".loc("GitHub"))
            assertEquals(
                "Note: 2 active session(s) are running on the host. Applying the update will restart Antigravity Desktop.",
                "注意：电脑端当前有 %d 个活跃会话运行中，应用更新会重启 Antigravity 桌面客户端。".loc(2)
            )
            assertEquals(
                "Describe what you want to automate for AI to set up, or configure a Cron schedule manually",
                "描述你想自动化的事项让 AI 帮你设计，或手动配置 Cron 计划".loc
            )
            assertEquals("Ready", com.antigravity.mobile.data.model.CockpitQuotaBucket(resetFriendly = "已就绪", resetTime = "2026-11-28T00:00:00Z").resetCountdownDisplay)

            L10n.setLanguagePreference("ja")
            assertEquals("オフライン", "未连接".loc)
            assertEquals("自動最小", "自动最紧".loc)
            assertEquals("コンテキスト内訳", "上下文占用分布".loc)
            assertEquals("圧縮済み", "已压缩".loc)
            assertEquals("スナップショット v3 を表示中", "正在查看历史快照 v%d".loc(3))
            assertEquals("1 件のサイド質問", "1 个旁路".loc)
            assertEquals("3 件のサイド質問", "%d 个旁路".loc(3))
            assertTrue("JA update banner should not leak Chinese", "注意：电脑端当前有 %d 个活跃会话运行中，应用更新会重启 Antigravity 桌面客户端。".loc(1).contains("アクティブ"))
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testDeviceTitleTargetLanguageAcrossLocales() {
        val prevLocale = Locale.getDefault()
        try {
            L10n.setLanguagePreference("system")

            Locale.setDefault(Locale.US)
            val en = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ENGLISH, en.kind)
            assertFalse("Smart Translation MUST be hidden/off for English", en.shouldShowSmartTranslation)
            assertEquals("en", en.bcp47Tag)

            Locale.setDefault(Locale.SIMPLIFIED_CHINESE)
            val zhCn = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE, zhCn.kind)
            assertTrue(zhCn.shouldShowSmartTranslation)
            assertEquals("zh-Hans", zhCn.bcp47Tag)

            Locale.setDefault(Locale.TAIWAN)
            val zhTw = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE, zhTw.kind)
            assertTrue(zhTw.shouldShowSmartTranslation)
            assertEquals("zh-Hant", zhTw.bcp47Tag)

            Locale.setDefault(Locale.JAPAN)
            val ja = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.JAPANESE, ja.kind)
            assertTrue(ja.shouldShowSmartTranslation)
            assertEquals("ja", ja.bcp47Tag)

            Locale.setDefault(Locale.ITALY)
            val itLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ITALIAN, itLocale.kind)
            assertTrue(itLocale.shouldShowSmartTranslation)
            assertEquals("it", itLocale.bcp47Tag)
            assertEquals("Italian", itLocale.englishDisplayName)
            assertEquals(L10n.AppLang.IT, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("pl-PL"))
            val plLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.POLISH, plLocale.kind)
            assertTrue(plLocale.shouldShowSmartTranslation)
            assertEquals("pl", plLocale.bcp47Tag)
            assertEquals("Polish", plLocale.englishDisplayName)
            assertEquals(L10n.AppLang.PL, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("ar-SA"))
            val arLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.ARABIC, arLocale.kind)
            assertTrue(arLocale.shouldShowSmartTranslation)
            assertEquals("ar", arLocale.bcp47Tag)
            assertEquals("Arabic", arLocale.englishDisplayName)
            assertEquals(L10n.AppLang.AR, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("uk-UA"))
            val ukLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.UKRAINIAN, ukLocale.kind)
            assertTrue(ukLocale.shouldShowSmartTranslation)
            assertEquals("uk", ukLocale.bcp47Tag)
            assertEquals("Ukrainian", ukLocale.englishDisplayName)
            assertEquals(L10n.AppLang.UK, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("he-IL"))
            val heLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW, heLocale.kind)
            assertTrue(heLocale.shouldShowSmartTranslation)
            assertEquals("he", heLocale.bcp47Tag)
            assertEquals("Hebrew", heLocale.englishDisplayName)
            assertEquals(L10n.AppLang.HE, L10n.currentLang)

            @Suppress("DEPRECATION")
            Locale.setDefault(Locale("iw", "IL"))
            val legacyIw = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.HEBREW, legacyIw.kind)
            assertEquals("he", legacyIw.bcp47Tag)

            Locale.setDefault(Locale.forLanguageTag("ms-MY"))
            val msLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.MALAY, msLocale.kind)
            assertTrue(msLocale.shouldShowSmartTranslation)
            assertEquals("ms", msLocale.bcp47Tag)
            assertEquals("Malay", msLocale.englishDisplayName)
            assertEquals(L10n.AppLang.MS, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("nl-NL"))
            val nlLocale = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.OTHER_NON_ENGLISH, nlLocale.kind)
            assertTrue(nlLocale.shouldShowSmartTranslation)
            assertEquals("nl-NL", nlLocale.bcp47Tag)
            assertEquals("Dutch", nlLocale.englishDisplayName)
            assertEquals(L10n.AppLang.EN, L10n.currentLang)

            Locale.setDefault(Locale.FRANCE)
            val fr = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.FRENCH, fr.kind)
            assertTrue(fr.shouldShowSmartTranslation)
            assertEquals("fr", fr.bcp47Tag)
            assertEquals("French", fr.englishDisplayName)
            assertEquals(L10n.AppLang.FR, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("id-ID"))
            val idLang = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN, idLang.kind)
            assertTrue(idLang.shouldShowSmartTranslation)
            assertEquals("id", idLang.bcp47Tag)
            assertEquals("Indonesian", idLang.englishDisplayName)

            @Suppress("DEPRECATION")
            Locale.setDefault(Locale("in", "ID"))
            val legacyIn = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.INDONESIAN, legacyIn.kind)
            assertEquals("id", legacyIn.bcp47Tag)

            Locale.setDefault(Locale.forLanguageTag("th-TH"))
            val th = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.THAI, th.kind)
            assertTrue(th.shouldShowSmartTranslation)
            assertEquals("th", th.bcp47Tag)
            assertEquals("Thai", th.englishDisplayName)

            Locale.setDefault(Locale.KOREA)
            val ko = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.KOREAN, ko.kind)
            assertTrue(ko.shouldShowSmartTranslation)
            assertEquals("ko", ko.bcp47Tag)
            assertEquals("Korean", ko.englishDisplayName)

            Locale.setDefault(Locale.forLanguageTag("vi-VN"))
            val vi = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.VIETNAMESE, vi.kind)
            assertTrue(vi.shouldShowSmartTranslation)
            assertEquals("vi", vi.bcp47Tag)
            assertEquals("Vietnamese", vi.englishDisplayName)

            Locale.setDefault(Locale.forLanguageTag("pt-BR"))
            val ptBR = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.PORTUGUESE_BR, ptBR.kind)
            assertTrue(ptBR.shouldShowSmartTranslation)
            assertEquals("pt-BR", ptBR.bcp47Tag)
            assertEquals("Portuguese (Brazil)", ptBR.englishDisplayName)

            Locale.setDefault(Locale.forLanguageTag("ru-RU"))
            val ru = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.RUSSIAN, ru.kind)
            assertTrue(ru.shouldShowSmartTranslation)
            assertEquals("ru", ru.bcp47Tag)
            assertEquals("Russian", ru.englishDisplayName)

            Locale.setDefault(Locale.forLanguageTag("es-ES"))
            val es = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SPANISH, es.kind)
            assertTrue(es.shouldShowSmartTranslation)
            assertEquals("es", es.bcp47Tag)
            assertEquals("Spanish", es.englishDisplayName)

            Locale.setDefault(Locale.forLanguageTag("de-DE"))
            val de = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.GERMAN, de.kind)
            assertTrue(de.shouldShowSmartTranslation)
            assertEquals("de", de.bcp47Tag)
            assertEquals("German", de.englishDisplayName)

            // Explicit app preference "zh" must also resolve to Simplified Chinese even on en-US OS
            Locale.setDefault(Locale.US)
            L10n.setLanguagePreference("zh")
            val forcedZh = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.SIMPLIFIED_CHINESE, forcedZh.kind)
            assertEquals("zh-Hans", forcedZh.bcp47Tag)
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testAutomationScheduleSummaryLocaleFormatting() {
        val prevLocale = Locale.getDefault()
        try {
            L10n.setLanguagePreference("system")
            Locale.setDefault(Locale.forLanguageTag("nl-NL"))
            assertEquals(
                "Mon, Wed, Fri 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.ITALY)
            assertEquals(
                "Lun, Mer, Ven 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("pl-PL"))
            assertEquals(
                "Pn, Śr, Pt 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("ar-SA"))
            assertEquals(
                "الإثنين، الأربعاء، الجمعة 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("uk-UA"))
            assertEquals(
                "Пн, Ср, Пт 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("he-IL"))
            assertEquals(
                "שני, רביעי, שישי 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("ms-MY"))
            assertEquals(
                "Isn, Rab, Jum 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.FRANCE)
            assertEquals(
                "Lun, Mer, Ven 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("id-ID"))
            assertEquals(
                "Sen, Rab, Jum 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.forLanguageTag("th-TH"))
            assertEquals(
                "จ., พ., ศ. 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.SIMPLIFIED_CHINESE)
            assertEquals(
                "周一、周三、周五 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            Locale.setDefault(Locale.TAIWAN)
            assertEquals(
                "週一、週三、週五 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testTraditionalChineseDetectionTerminologyAndComponents() {
        val prevLocale = Locale.getDefault()
        try {
            // 1. System locale detection for Taiwan, Hong Kong, Macau, and script=Hant
            L10n.setLanguagePreference("system")

            Locale.setDefault(Locale.TAIWAN)
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)
            assertTrue(L10n.isTraditionalChinese)
            assertTrue(L10n.isChinese)
            assertFalse(L10n.isSimplifiedChinese)

            Locale.setDefault(Locale.forLanguageTag("zh-HK"))
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("zh-MO"))
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("zh-Hant"))
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("zh-Hant-SG"))
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)

            Locale.setDefault(Locale.forLanguageTag("zh-Hans-TW"))
            assertEquals(L10n.AppLang.ZH, L10n.currentLang)

            // 2. Explicit preference "zh-Hant" even on en-US system locale
            Locale.setDefault(Locale.US)
            L10n.setLanguagePreference("zh-Hant")
            assertEquals("zh-Hant", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.ZH_HANT, L10n.currentLang)

            val devLang = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TRADITIONAL_CHINESE, devLang.kind)
            assertEquals("zh-Hant", devLang.bcp47Tag)
            assertTrue(devLang.shouldShowSmartTranslation)

            // 3. Taiwan/HK glossary authenticity checks (not naive char-by-char)
            assertEquals("程式碼", "代码".loc)
            assertEquals("專案", "项目".loc)
            assertEquals("終端機", "终端".loc)
            assertEquals("設定", "设置".loc)
            assertEquals("檔案", "文件".loc)
            assertEquals("資料夾", "目录".loc)
            assertEquals("儲存", "保存".loc)
            assertEquals("快取", "缓存".loc)
            assertEquals("重新整理", "刷新".loc)
            assertEquals("截圖", "截屏".loc)
            assertEquals("推播通知", "推送通知".loc)
            assertEquals("貼上", "粘贴".loc)
            assertEquals("搜尋", "搜索".loc)
            assertEquals("收合", "收起".loc)
            assertEquals("傳送", "发送".loc)
            assertEquals("裝置配對", "设备配对".loc)
            assertEquals("對話清單", "会话列表".loc)
            assertEquals("執行終端機指令", "运行终端命令".loc)
            assertEquals("已複製 LaTeX 公式", "已复制 LaTeX 公式".loc)
            assertFalse("No iOS mention in ZH_HANT alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))

            // 4. Pattern rules in Traditional Chinese
            assertEquals("12 個檔案", "12 个文件".loc)
            assertEquals("5 個背景任務執行中（2 個常駐）", "5 个后台任务运行中（2 个常驻）".loc)
            assertEquals("7 次工具呼叫", "7 次工具调用".loc)
            assertEquals("Live · 共 15 則訊息", "Live · 共 15 条消息".loc)
            assertEquals("3 略過", "3 跳过".loc)
            assertEquals("5小時勻速應剩 (游標位)", "5小时匀速应剩 (游标位)".loc)
            assertEquals("正在檢視歷史快照 v3", "正在查看历史快照 v3".loc)

            // 5. Voice troubleshoot prompt in ZH_HANT
            val hantPrompt = VoiceCallManager.troubleshootPrompt(L10n.AppLang.ZH_HANT)
            assertTrue(hantPrompt.contains("【任務】"))
            assertTrue(hantPrompt.contains("網路"))
            assertFalse(hantPrompt.contains("Clash"))

            // 6. DesktopToolFormatter in ZH_HANT
            assertEquals("已讀取", com.antigravity.mobile.ui.components.DesktopToolFormatter.localizedPrefix("Read", L10n.AppLang.ZH_HANT))
            assertEquals("已建立", com.antigravity.mobile.ui.components.DesktopToolFormatter.localizedPrefix("Created", L10n.AppLang.ZH_HANT))
            assertEquals("已執行", com.antigravity.mobile.ui.components.DesktopToolFormatter.localizedPrefix("Ran", L10n.AppLang.ZH_HANT))
            assertEquals("3 筆結果", com.antigravity.mobile.ui.components.DesktopToolFormatter.resultsBadge(3, L10n.AppLang.ZH_HANT))

            // 7. TokenBookEquivalent in ZH_HANT (authentic TW/HK titles)
            val history = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 500_000L,
                    totalTokens = 500_000L
                )
            )
            val bookEq = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(history, nowMs = 0L)
            assertNotNull(bookEq)
            assertEquals("《動物農莊》", bookEq!!.bookTitle)
            assertTrue(bookEq.sentence.contains("近 7 日用量相當於"))

            // 8. Release notes Traditional Chinese preference with fallback to Simplified Chinese
            val multiNotes = """
                ## 🇹🇼 繁體中文
                - 新增繁體中文語系支援
                ## 🇨🇳 简体中文
                - 新增繁体中文支持
                ## 🇺🇸 English
                - Added Traditional Chinese support
            """.trimIndent()
            val hantNotes = com.antigravity.mobile.data.service.AppUpdateParser.formatReleaseNotes(
                multiNotes,
                preferChinese = false,
                preferJapanese = false,
                preferTraditionalChinese = true
            )
            assertTrue(hantNotes.contains("繁體中文語系支援"))
            assertFalse(hantNotes.contains("English"))
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testTurkishDetectionNormalizationParityAndSafety() {
        val prevLocale = Locale.getDefault()
        try {
            // 1. System locale detection for tr / tr-TR / tr-CY
            L10n.setLanguagePreference("system")
            Locale.setDefault(Locale.forLanguageTag("tr-TR"))
            assertEquals(L10n.AppLang.TR, L10n.currentLang)
            assertTrue(L10n.isTurkish)
            assertTrue(L10n.isTr())
            assertFalse(L10n.isEnglish)
            assertFalse(L10n.isJapanese)
            assertFalse(L10n.isChinese)

            Locale.setDefault(Locale.forLanguageTag("tr-CY"))
            assertEquals(L10n.AppLang.TR, L10n.currentLang)
            assertTrue(L10n.isTr())

            // 2. Normalization under Turkish default locale (dotted-I / dotless-I safety)
            L10n.setLanguagePreference("TR")
            assertEquals("tr", L10n.getLanguagePreference())
            L10n.setLanguagePreference("tr_TR")
            assertEquals("tr", L10n.getLanguagePreference())
            L10n.setLanguagePreference("tr-CY")
            assertEquals("tr", L10n.getLanguagePreference())
            L10n.setLanguagePreference("EN")
            assertEquals("en", L10n.getLanguagePreference())
            assertEquals(L10n.AppLang.EN, L10n.currentLang)
            L10n.setLanguagePreference("JA")
            assertEquals("ja", L10n.getLanguagePreference())

            // 3. Explicit "tr" preference on en-US OS
            Locale.setDefault(Locale.US)
            L10n.setLanguagePreference("tr")
            assertEquals(L10n.AppLang.TR, L10n.currentLang)
            assertTrue(L10n.isTr())
            assertEquals("Ayarlar", "设置".loc)
            assertEquals("Cihaz Eşleştirme", "设备配对".loc)
            assertEquals("Sohbetler", "会话列表".loc)
            assertEquals("Gönder", "发送".loc)
            assertEquals("Durdur", "停止".loc)
            assertEquals("Sistem", "跟随系统".loc)
            assertEquals("Çevrimdışı", "未连接".loc)
            assertEquals("Eşleştirmeyi Kaldır", "解除配对".loc)
            assertEquals("Terminal Komutu Çalıştır", "运行终端命令".loc)
            assertFalse("No iOS mention in TR album permission text", "未获得相册权限，请在系统设置中开启".loc.contains("iOS"))
            assertFalse("No iOS mention in TR alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("No iOS mention in TR photos permission prompt", "请在系统“设置”中允许 Multigravity 访问相册以保存图片。".loc.contains("iOS"))

            // 4. 100% DICT_TR vs DICT_EN key & placeholder parity + zero CJK leakage
            val dictEn = L10n.dictEnForTest()
            val dictTr = L10n.dictTrForTest()
            assertEquals("dictTr must have 100% key parity with dictEn", dictEn.keys, dictTr.keys)
            assertEquals(
                "patternRulesTr must match patternRulesEn count",
                L10n.patternRuleCountForTest(L10n.AppLang.EN),
                L10n.patternRuleCountForTest(L10n.AppLang.TR)
            )
            val phRegex = Regex("""%(?:\d+\$)?[+#0\- ,.(]*(?:\d+)?(?:\.\d+)?(?:ll|l|h)?[sdfxXeEgGc@%]""")
            val cjkRegex = Regex("""[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff]""")
            for ((k, enVal) in dictEn) {
                val trVal = dictTr[k]
                assertNotNull("Missing TR translation for key: $k", trVal)
                if (enVal.isNotBlank()) {
                    assertTrue("Blank TR translation for key: $k", trVal!!.isNotBlank())
                }
                assertFalse("CJK leaked in TR translation for key=$k -> $trVal", cjkRegex.containsMatchIn(trVal!!))
                val enPh = phRegex.findAll(enVal).map { it.value }.sorted().toList()
                val trPh = phRegex.findAll(trVal).map { it.value }.sorted().toList()
                assertEquals("Placeholder mismatch for key=$k (EN=$enVal vs TR=$trVal)", enPh, trPh)
            }

            // 5. Pattern rules in Turkish
            assertEquals("3/5 adım", "3/5 步".loc)
            assertEquals("2 başarısız", "2 失败".loc)
            assertEquals("1 atlandı", "1 跳过".loc)
            assertEquals("5 sn önce", "5 秒前".loc)
            assertEquals("10 dk önce", "10 分钟前".loc)
            assertEquals("2 sa önce", "2 小时前".loc)
            assertEquals("3 gün önce", "3 天前".loc)
            assertEquals("12 dosya", "12 个文件".loc)
            assertEquals("4 çalışma alanı", "4 个工作区".loc)
            assertEquals("3 Subagent çalışıyor", "3 个子代理运行中".loc)
            assertEquals("5 arka plan görevi çalışıyor (2 kalıcı)", "5 个后台任务运行中（2 个常驻）".loc)
            assertEquals("7 araç çağrısı", "7 次工具调用".loc)
            assertEquals("#42 Panosu", "#42 看板".loc)
            assertEquals("Canlı · 15 mesaj", "Live · 共 15 条消息".loc)
            assertEquals("5 Saat Eşit Tempo Kalanı", "5 Saat匀速应剩 (游标位)".loc)
            assertEquals("5 Saat Eşit Tempo Referansı", "5 Saat匀速应耗基准".loc)
            assertEquals("Anlık görüntü v3 görüntüleniyor", "正在查看历史快照 v3".loc)
            assertTrue(
                "当前额度已消耗 0.3%，低于或符合 5 Saat时间匀速基准线 (14.3%)。剩余额度充足，无需担心断粮。".loc
                    .contains("5 Saat eşit tempo referansının (14.3%) altında")
            )

            // 6. English-first fallback when a Turkish key/pattern is missing
            assertEquals(
                "Settings",
                L10n.translateWithFallback(
                    chinese = "设置",
                    lang = L10n.AppLang.TR,
                    trDict = emptyMap(),
                    trRules = emptyList()
                )
            )
            assertEquals(
                "3m ago",
                L10n.translateWithFallback(
                    chinese = "3 分钟前",
                    lang = L10n.AppLang.TR,
                    trDict = emptyMap(),
                    trRules = emptyList()
                )
            )

            // 7. DeviceTitleTargetLanguage for Turkish
            val trDevLang = com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.current()
            assertEquals(com.antigravity.mobile.data.service.DeviceTitleTargetLanguage.Kind.TURKISH, trDevLang.kind)
            assertEquals("tr", trDevLang.bcp47Tag)
            assertEquals("Turkish", trDevLang.englishDisplayName)
            assertTrue(trDevLang.shouldShowSmartTranslation)

            // 8. Voice troubleshoot localization & prompt
            val networkChecklistKey = "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）"
            assertFalse("TR network hint must not mention TUN", networkChecklistKey.loc.contains("TUN"))
            val trPrompt = VoiceCallManager.troubleshootPrompt(L10n.AppLang.TR)
            assertTrue(trPrompt.contains("[Görev]"))
            assertFalse(trPrompt.contains("Clash"))
            assertFalse(trPrompt.contains("TUN"))

            // 9. AutomationCronHelper, DesktopToolFormatter, TokenBookEquivalent
            assertEquals(
                "Pzt, Çar, Cum 09:05",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("5 9 * * 1,3,5")
            )
            assertEquals("Okundu", com.antigravity.mobile.ui.components.DesktopToolFormatter.localizedPrefix("Read", L10n.AppLang.TR))
            assertEquals("Oluşturuldu", com.antigravity.mobile.ui.components.DesktopToolFormatter.localizedPrefix("Created", L10n.AppLang.TR))
            assertEquals("3 sonuç", com.antigravity.mobile.ui.components.DesktopToolFormatter.resultsBadge(3, L10n.AppLang.TR))

            val history = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 500_000L,
                    totalTokens = 500_000L
                )
            )
            val bookEq = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(history, nowMs = 0L)
            assertNotNull(bookEq)
            assertEquals("Hayvan Çiftliği", bookEq!!.bookTitle)
            assertTrue(bookEq.sentence.contains("Son 7 gün token"))

            // 10. Turkish UI uppercase & Locale("tr") protocol dotted-I safety
            assertEquals("GİZLİLİK", L10n.uppercaseUi("Gizlilik"))
            assertEquals("İPTAL", L10n.uppercaseUi("İptal"))
            Locale.setDefault(Locale.forLanguageTag("tr-TR"))
            assertEquals(
                "openai|https://api.openai.com",
                com.antigravity.mobile.data.service.AIAssistCache.originSlotKey(
                    "OPENAI",
                    "HTTPS://API.OPENAI.COM/v1",
                    emptyList()
                )
            )
            assertEquals(
                "ebc7975d168a5927b05392f8970dd54d46334cc8d4cbafc6d4887ec71cd479df",
                com.antigravity.mobile.data.service.AppUpdateParser.parseGitHubAssetDigest(
                    "SHA256:EBC7975D168A5927B05392F8970DD54D46334CC8D4CBAFC6D4887EC71CD479DF"
                )
            )
            assertEquals("Hazır", com.antigravity.mobile.data.model.CockpitQuotaBucket(resetFriendly = "已就绪", resetTime = "2026-11-28T00:00:00Z").resetCountdownDisplay)
            assertEquals("Hazır", com.antigravity.mobile.data.model.CockpitQuotaBucket(resetFriendly = "Ready", resetTime = "2026-11-28T00:00:00Z").resetCountdownDisplay)
            assertEquals("3sa 42dk", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("4g 16sa", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("<1dk", L10n.localizeResetFriendly("<1m"))
            assertEquals("Gemini · 5 sa", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Haftalık", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertEquals("%76", L10n.formatPercent(76.0, decimals = 0))
            assertEquals("%86.0", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("İş Akışı", "工作流".loc)
            assertEquals("Giriş", "输入".loc)
            assertEquals("Çıkış", "输出".loc)
            assertEquals("Düşünme", "思考".loc)
            assertEquals("Önbellek", "缓存命中".loc)
            assertEquals("Komut, sohbet veya çalışma alanı ara", "搜索命令、会话标题或工作区".loc)
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testWorkbenchAndNotificationSoundsLocalization() {
        val prevLocale = Locale.getDefault()
        try {
            // English
            L10n.setLanguagePreference("en")
            assertEquals("Workbench Mode", "工作台模式".loc)
            assertEquals("3/5 On", "已开 %d/5".loc(3))
            assertEquals("Failure & Errors", "失败与异常".loc)
            assertEquals("Suspense", "悬疑低音".loc)
            assertEquals("Restore Default Sounds", "恢复默认提示音".loc)
            assertEquals("Follow system default alert sound", "跟随系统默认提示音".loc)
            assertEquals("No Running chats in \"Demo\"", "「%s」暂无%s会话".loc("Demo", "Running"))
            assertEquals("Show 4 More", "展开其余 %d 个会话".loc(4))
            assertEquals("Tasks 2 · Agents 1", "终端 %1\$d · 子智能体 %2\$d".loc(2, 1))
            assertEquals("Show Original", "查看原文".loc)

            // Japanese
            L10n.setLanguagePreference("ja")
            assertEquals("ワークベンチモード", "工作台模式".loc)
            assertEquals("3/5 オン", "已开 %d/5".loc(3))
            assertEquals("失敗と異常", "失败与异常".loc)
            assertEquals("システム標準の通知音を使用", "跟随系统默认提示音".loc)
            assertEquals("「Demo」に実行中の会話はありません", "「%s」暂无%s会话".loc("Demo", "実行中"))
            assertEquals("ターミナル 2 · サブAgent 1", "终端 %1\$d · 子智能体 %2\$d".loc(2, 1))

            // Traditional Chinese
            L10n.setLanguagePreference("zh-Hant")
            assertEquals("工作台模式", "工作台模式".loc)
            assertEquals("已開 3/5", "已开 %d/5".loc(3))
            assertEquals("失敗與異常", "失败与异常".loc)
            assertEquals("跟隨系統預設提示音", "跟随系统默认提示音".loc)
            assertEquals("「Demo」暫無執行中對話", "「%s」暂无%s会话".loc("Demo", "執行中"))
            assertEquals("終端 2 · 子智慧體 1", "终端 %1\$d · 子智能体 %2\$d".loc(2, 1))

            // Turkish
            L10n.setLanguagePreference("tr")
            assertEquals("Çalışma Tezgahı Modu", "工作台模式".loc)
            assertEquals("3/5 Açık", "已开 %d/5".loc(3))
            assertEquals("Başarısızlık ve Hatalar", "失败与异常".loc)
            assertEquals("Sistem varsayılan bildirim sesini kullan", "跟随系统默认提示音".loc)
            assertEquals("\"Demo\" içinde Çalışıyor sohbet yok", "「%s」暂无%s会话".loc("Demo", "Çalışıyor"))
            assertEquals("Görev 2 · Ajan 1", "终端 %1\$d · 子智能体 %2\$d".loc(2, 1))

            // Key-set parity & zero-duplicate check across all 19 localized dictionaries
            val enKeys = L10n.dictEnForTest().keys
            assertEquals(enKeys, L10n.dictJaForTest().keys)
            assertEquals(enKeys, L10n.dictZhHantForTest().keys)
            assertEquals(enKeys, L10n.dictTrForTest().keys)
            assertEquals(enKeys, L10n.dictViForTest().keys)
            assertEquals(enKeys, L10n.dictKoForTest().keys)
            assertEquals(enKeys, L10n.dictPtBRForTest().keys)
            assertEquals(enKeys, L10n.dictRuForTest().keys)
            assertEquals(enKeys, L10n.dictEsForTest().keys)
            assertEquals(enKeys, L10n.dictDeForTest().keys)
            assertEquals(enKeys, L10n.dictFrForTest().keys)
            assertEquals(enKeys, L10n.dictIdForTest().keys)
            assertEquals(enKeys, L10n.dictThForTest().keys)
            assertEquals(enKeys, L10n.dictItForTest().keys)
            assertEquals(enKeys, L10n.dictPlForTest().keys)
            assertEquals(enKeys, L10n.dictArForTest().keys)
            assertEquals(enKeys, L10n.dictUkForTest().keys)
            assertEquals(enKeys, L10n.dictHeForTest().keys)
            assertEquals(enKeys, L10n.dictMsForTest().keys)
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.EN))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.JA))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.ZH_HANT))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.TR))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.VI))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.KO))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.PT_BR))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.RU))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.ES))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.DE))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.FR))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.ID))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.TH))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.IT))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.PL))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.AR))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.UK))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.HE))
            assertEquals(emptyList<String>(), L10n.duplicateKeysForTest(L10n.AppLang.MS))

            // Deduplicated canonical translations & banked quota reset partial scope pills across all 5 languages
            val partialReset = com.antigravity.mobile.data.model.BankedQuotaReset(
                bucketIds = listOf("gemini-5h", "claude-weekly")
            )
            L10n.setLanguagePreference("zh")
            assertEquals(listOf("Gemini · 5小时", "Claude · 每周"), partialReset.scopePills)

            L10n.setLanguagePreference("zh-Hant")
            assertEquals("新增對話", "新建对话".loc)
            assertEquals("首頁清單", "首页列表".loc)
            assertEquals("釘選工作區", "置顶工作区".loc)
            assertEquals("在此工作區新增對話", "在此工作区新建会话".loc)
            assertEquals(listOf("Gemini · 5小時", "Claude · 每週"), partialReset.scopePills)

            L10n.setLanguagePreference("en")
            assertEquals("New Chat", "新建对话".loc)
            assertEquals("Standby", "待命".loc)
            assertEquals("Git Branch", "Git 分支".loc)
            assertEquals("1 background task running across workspaces", "工作区共有 %d 个后台任务运行中".loc(1))
            assertEquals("3 background tasks running across workspaces", "工作区共有 %d 个后台任务运行中".loc(3))
            assertEquals("1 conversation turn", "共 %d 轮问答步骤".loc(1))
            assertEquals("4 conversation turns", "共 %d 轮问答步骤".loc(4))
            assertEquals("1 workspace", "%d 个工作区".loc(1))
            assertEquals("3 workspaces", "%d 个工作区".loc(3))
            assertEquals(listOf("Gemini · 5h", "Claude · Weekly"), partialReset.scopePills)

            L10n.setLanguagePreference("ja")
            assertEquals("新規チャット", "新建对话".loc)
            assertEquals(listOf("Gemini · 5時間", "Claude · 週間"), partialReset.scopePills)

            L10n.setLanguagePreference("tr")
            assertEquals("Yeni Sohbet", "新建对话".loc)
            assertEquals("Hazır değil", "暂不可用".loc)
            assertEquals("İncele", "审核".loc)
            assertEquals("İstem Öneri Çipleri", "提示词建议胶囊".loc)
            assertEquals("Gerilim", "悬疑低音".loc)
            assertEquals("Git Dalı", "Git 分支".loc)
            assertEquals("Bağlantı Kontrolü", "链路自检".loc)
            assertTrue("TR step-3 copy should align with Bağlantı Kontrolü button", "可使用下方「一键链路自检」快速定位具体中断环节".loc.contains("Bağlantı Kontrolü'nü"))
            assertTrue("TR tap copy should align with Bağlantı Kontrolü button", "点击下方「一键链路自检」查看断在哪一跳".loc.contains("Bağlantı Kontrolü'ne"))
            assertEquals("Onayla", "安全确认".loc)
            assertEquals("Sabitlemeyi Kaldır", "取消置顶工作区".loc)
            assertEquals("Taslak Mac üzerinde güncellendi", "检测到来自 %s 的草稿更新".loc("Mac"))
            assertEquals(listOf("Gemini · 5 sa", "Claude · Haftalık"), partialReset.scopePills)
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testAssetBackedDictionariesLoadLazilyPerActiveLanguage() {
        val prevLocale = Locale.getDefault()
        try {
            L10n.clearPackCache()
            L10n.setLanguagePreference("zh")
            assertEquals("设置", "设置".loc)
            assertEquals(emptySet<L10n.AppLang>(), L10n.loadedLangsForTest())

            L10n.setLanguagePreference("tr")
            assertEquals("Ayarlar", "设置".loc)
            assertEquals(setOf(L10n.AppLang.TR), L10n.loadedLangsForTest())

            L10n.setLanguagePreference("en")
            assertEquals("Settings", "设置".loc)
            assertEquals(setOf(L10n.AppLang.TR, L10n.AppLang.EN), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("vi")
            assertEquals("Cài đặt", "设置".loc)
            assertEquals(setOf(L10n.AppLang.VI), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("ko")
            assertEquals("설정", "设置".loc)
            assertEquals(setOf(L10n.AppLang.KO), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("pt-BR")
            assertEquals("Configurações", "设置".loc)
            assertEquals(setOf(L10n.AppLang.PT_BR), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("ru")
            assertEquals("Настройки", "设置".loc)
            assertEquals(setOf(L10n.AppLang.RU), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("es")
            assertEquals("Ajustes", "设置".loc)
            assertEquals(setOf(L10n.AppLang.ES), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("de")
            assertEquals("Einstellungen", "设置".loc)
            assertEquals(setOf(L10n.AppLang.DE), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("fr")
            assertEquals("Paramètres", "设置".loc)
            assertEquals(setOf(L10n.AppLang.FR), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("id")
            assertEquals("Pengaturan", "设置".loc)
            assertEquals(setOf(L10n.AppLang.ID), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("in")
            assertEquals("Pengaturan", "设置".loc)
            assertEquals(setOf(L10n.AppLang.ID), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("th")
            assertEquals("การตั้งค่า", "设置".loc)
            assertEquals(setOf(L10n.AppLang.TH), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("it")
            assertEquals("Impostazioni", "设置".loc)
            assertEquals(setOf(L10n.AppLang.IT), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("pl")
            assertEquals("Ustawienia", "设置".loc)
            assertEquals(setOf(L10n.AppLang.PL), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("ar")
            assertEquals("الإعدادات", "设置".loc)
            assertEquals(setOf(L10n.AppLang.AR), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("uk")
            assertEquals("Налаштування", "设置".loc)
            assertEquals(setOf(L10n.AppLang.UK), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("he")
            assertEquals("הגדרות", "设置".loc)
            assertEquals(setOf(L10n.AppLang.HE), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("iw")
            assertEquals("הגדרות", "设置".loc)
            assertEquals(setOf(L10n.AppLang.HE), L10n.loadedLangsForTest())

            L10n.clearPackCache()
            L10n.setLanguagePreference("ms")
            assertEquals("Tetapan", "设置".loc)
            assertEquals(setOf(L10n.AppLang.MS), L10n.loadedLangsForTest())
        } finally {
            L10n.clearPackCache()
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testViKoPtBRQualityPlaceholdersAndRules() {
        val prevLocale = Locale.getDefault()
        val cjkRe = Regex("[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]")
        val forbiddenRe = Regex("(反代|反向代理|封号|封號|reverse\\s*proxy|リバースプロキシ|proxy\\s*ngược|역방향\\s*프록시|proxy\\s*reverso|proxy\\s*inverso|proxy\\s*inverse|proksi\\s*balik|proksi\\s*songsang|พร็อกซีย้อนกลับ|обратн\\w*\\s*прокси|зворотн\\w*\\s*проксі|реверс\\w*\\s*проксі|odwrotn\\w*\\s*proxy|بروكسي\\s*عكسي|وكيل\\s*عكسي|פרוקסי\\s*הפוך|khóa\\s*tài\\s*khoản|계정\\s*정지|계정\\s*차단|banimento\\s*de\\s*conta|блокировк\\w*\\s*аккаунт|бан\\s*аккаунт|блокуванн\\w*\\s*акаунт|блокуванн\\w*\\s*обліков|бан\\s*акаунт|бан\\s*обліков|bloqueo\\s*de\\s*cuenta|suspensión\\s*de\\s*cuenta|kontosperrung|account-sperre|bannissement\\s*de\\s*compte|compte\\s*banni|suspension\\s*de\\s*compte|pemblokiran\\s*akun|akun\\s*diblokir|sekatan\\s*akaun|akaun\\s*disekat|penggantungan\\s*akaun|ถูกแบน|แบนบัญชี|ระงับบัญชี|blocco\\s*(?:dell')?account|account\\s*bloccato|sospensione\\s*(?:dell')?account|blokad\\w*\\s*konta|zablokowan\\w*\\s*kont|zawieszeni\\w*\\s*konta|ban\\s*konta|حظر\\s*الحساب|تجميد\\s*الحساب|حظر|חסימת\\s*חשבון|השעיית\\s*חשבון)", RegexOption.IGNORE_CASE)
        val iosLeakRe = Regex("(Dynamic\\s*Island|動態島|灵动岛|الجزيرة\\s*الديناميكية|Динамічн\\w*\\s*остр|האי\\s*הדינמי|Pulau\\s*Dinamik)", RegexOption.IGNORE_CASE)
        val placeholderRe = Regex("(%\\d+\\$[@sdif]|%\\.\\d+f|%[sdif]|\\{[a-zA-Z0-9_]+\\})")
        val enDict = L10n.dictEnForTest()

        val allPacks = listOf(
            "en" to enDict,
            "ja" to L10n.dictJaForTest(),
            "zh-Hant" to L10n.dictZhHantForTest(),
            "tr" to L10n.dictTrForTest(),
            "vi" to L10n.dictViForTest(),
            "ko" to L10n.dictKoForTest(),
            "pt-BR" to L10n.dictPtBRForTest(),
            "ru" to L10n.dictRuForTest(),
            "es" to L10n.dictEsForTest(),
            "de" to L10n.dictDeForTest(),
            "fr" to L10n.dictFrForTest(),
            "id" to L10n.dictIdForTest(),
            "th" to L10n.dictThForTest(),
            "it" to L10n.dictItForTest(),
            "pl" to L10n.dictPlForTest(),
            "ar" to L10n.dictArForTest(),
            "uk" to L10n.dictUkForTest(),
            "he" to L10n.dictHeForTest(),
            "ms" to L10n.dictMsForTest(),
        )
        for ((lang, dict) in allPacks) {
            assertEquals("Key count parity for $lang", enDict.size, dict.size)
            for ((k, v) in dict) {
                assertFalse(
                    "Literal \\\\n double-escape in $lang[$k]: $v",
                    v.contains("\\n")
                )
                assertFalse(
                    "Forbidden term in $lang[$k]: $v",
                    forbiddenRe.containsMatchIn(v)
                )
                assertFalse(
                    "iOS-only Dynamic Island leak in Android $lang[$k]: $v",
                    iosLeakRe.containsMatchIn(v)
                )
            }
        }

        val packs = listOf(
            "vi" to L10n.dictViForTest(),
            "ko" to L10n.dictKoForTest(),
            "pt-BR" to L10n.dictPtBRForTest(),
            "ru" to L10n.dictRuForTest(),
            "es" to L10n.dictEsForTest(),
            "de" to L10n.dictDeForTest(),
            "fr" to L10n.dictFrForTest(),
            "id" to L10n.dictIdForTest(),
            "th" to L10n.dictThForTest(),
            "it" to L10n.dictItForTest(),
            "pl" to L10n.dictPlForTest(),
            "ar" to L10n.dictArForTest(),
            "uk" to L10n.dictUkForTest(),
            "he" to L10n.dictHeForTest(),
            "ms" to L10n.dictMsForTest(),
        )
        for ((lang, dict) in packs) {
            assertEquals("Key count parity for $lang", enDict.size, dict.size)
            for ((k, enVal) in enDict) {
                val trVal = dict[k] ?: error("Missing key $k in $lang")
                if (enVal.isNotBlank()) {
                    assertTrue("Empty value in $lang for key $k", trVal.isNotBlank())
                }
                assertFalse("CJK leak in $lang[$k]: $trVal", cjkRe.containsMatchIn(trVal))
                assertFalse("Forbidden term in $lang[$k]: $trVal", forbiddenRe.containsMatchIn(trVal))
                val enPh = placeholderRe.findAll(enVal).map { it.value }.sorted().toList()
                val trPh = placeholderRe.findAll(trVal).map { it.value }.sorted().toList()
                assertEquals("Placeholder mismatch in $lang[$k]", enPh, trPh)
            }
        }

        try {
            // Pattern rules, quota formatting, and zero Clash/TUN troubleshoot prompts
            for (lang in listOf(L10n.AppLang.VI, L10n.AppLang.KO, L10n.AppLang.PT_BR, L10n.AppLang.RU, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.TH, L10n.AppLang.IT, L10n.AppLang.PL, L10n.AppLang.AR, L10n.AppLang.UK, L10n.AppLang.HE, L10n.AppLang.MS)) {
                assertEquals(
                    "patternRules count for $lang must match EN",
                    L10n.patternRuleCountForTest(L10n.AppLang.EN),
                    L10n.patternRuleCountForTest(lang)
                )
                val prompt = VoiceCallManager.troubleshootPrompt(lang)
                assertFalse("$lang voice troubleshoot prompt must not mention Clash", prompt.contains("Clash", ignoreCase = true))
                assertFalse("$lang voice troubleshoot prompt must not mention TUN", prompt.contains("TUN"))
            }

            L10n.setLanguagePreference("vi")
            assertEquals("3 phút trước", "3 分钟前".loc)
            assertEquals("12 tệp", "12 个文件".loc)
            assertEquals("Ẩn", "忽略".loc)
            assertEquals("Bỏ qua", "跳过".loc)
            assertNotEquals("VI Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertEquals("Hệ thống", "系统".loc)
            assertEquals("Theo hệ thống", "跟随系统".loc)
            assertEquals("Tự động (thấp nhất)", "自动最紧".loc)
            assertEquals("Đếm ngược đặt lại", "重置倒计时".loc)
            assertEquals("Cần xử lý", "待处理".loc)
            assertEquals("Artifact", "产物".loc)
            assertEquals("4ng 16g", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("Gemini · 5 giờ", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("2 Workspace", "2 个工作区".loc)
            assertEquals("3 Subagent đang chạy", "3 个子代理运行中".loc)
            assertTrue("Welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in VI alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))

            L10n.setLanguagePreference("ko")
            assertEquals("3분 전", "3 分钟前".loc)
            assertEquals("파일 12개", "12 个文件".loc)
            assertEquals("시스템", "系统".loc)
            assertEquals("시스템 설정", "跟随系统".loc)
            assertEquals("처리 필요", "待处理".loc)
            assertEquals("확인 필요", "待确认".loc)
            assertEquals("추론", "思考".loc)
            assertEquals("4일 16시간", L10n.localizeResetFriendly("4d 16h"))
            assertEquals(
                "매주 일요일 18:30",
                com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("30 18 * * 0")
            )
            assertTrue("KO confirm dialog should contain real newline", "确定删除此会话吗？\n此操作将永久删除会话记录且无法撤销。".loc.contains('\n'))
            assertFalse("No iOS mention in KO alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))

            L10n.setLanguagePreference("pt-BR")
            assertEquals("há 3 min", "3 分钟前".loc)
            assertEquals("12 arquivos", "12 个文件".loc)
            assertEquals("Sistema", "系统".loc)
            assertEquals("Auto (menor cota)", "自动最紧".loc)
            assertEquals("Modificado", "修改".loc)
            assertEquals("Raciocínio", "思考".loc)
            assertEquals("Permissões do agente", "Agent 权限模式".loc)
            assertEquals("2º plano · 1", "%d 后台".loc(1))
            assertEquals("1 workspace", "%d 个工作区".loc(1))
            assertEquals("3 workspaces", "%d 个工作区".loc(3))
            assertEquals("1 conversa", "%d 个会话".loc(1))
            assertEquals("4 conversas", "%d 个会话".loc(4))
            assertEquals("1 anexo", "%d 个附件".loc(1))
            assertEquals("A cada 1 hora", "每 %d 小时".loc(1))
            assertEquals("A cada 3 horas", "每 %d 小时".loc(3))
            assertEquals("1 subagente iniciado em paralelo", "并行启动 %d 个子代理".loc(1))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertTrue("pt-BR welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in pt-BR alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))

            // Merged queue attachment tag localization (P0-2)
            val viQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.VI)
            assertEquals("Ảnh", viQ.image)
            assertEquals("Âm thanh", viQ.audio)
            assertEquals("Tài liệu", viQ.document)
            assertEquals(", ", viQ.joiner)
            val koQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.KO)
            assertEquals("이미지", koQ.image)
            assertEquals("동영상", koQ.video)
            assertEquals("오디오", koQ.audio)
            assertEquals("문서", koQ.document)
            val ptQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.PT_BR)
            assertEquals("Imagem", ptQ.image)
            assertEquals("Vídeo", ptQ.video)
            assertEquals("Áudio", ptQ.audio)
            assertEquals("Documento", ptQ.document)
            val zhQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.ZH)
            assertEquals("图片", zhQ.image)
            assertEquals("、", zhQ.joiner)

            // Localized timeout / network / 64MB / notification matching (P1-9)
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Hết thời gian kết nối"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("연결 시간이 초과됐어요"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Tempo limite de conexão esgotado"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Hết thời gian kết nối").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("연결할 수 없어요").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Sem conexão com a rede").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("파일이 릴레이 64MB 제한을 초과했어요").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Lỗi thực thi")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "승인 필요")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Aprovação pendente")
            )

            // Swarm duration & role localization (P2)
            assertEquals("28p", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.VI))
            assertEquals("28분", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.KO))
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.PT_BR))
            assertEquals("Ong thợ", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.VI))
            assertEquals("워커", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.KO))
            assertEquals("Agente", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.PT_BR))

            // Russian (ru) — Slavic pluralization (1 / 2 / 5 / 11), patterns, quota, diagnostics, swarm
            L10n.setLanguagePreference("ru")
            assertEquals("Настройки", "设置".loc)
            assertEquals("Новый чат", "新建对话".loc)
            assertEquals("3 мин назад", "3 分钟前".loc)
            assertEquals("1 файл", "1 个文件".loc)
            assertEquals("2 файла", "2 个文件".loc)
            assertEquals("12 файлов", "12 个文件".loc)
            assertEquals("1 чат", "%d 个会话".loc(1))
            assertEquals("3 чата", "%d 个会话".loc(3))
            assertEquals("Чатов: 5", "%d 个会话".loc(5))
            assertEquals("1 рабочая область", "%d 个工作区".loc(1))
            assertEquals("2 рабочие области", "%d 个工作区".loc(2))
            assertEquals("5 рабочих областей", "%d 个工作区".loc(5))
            assertEquals("1 раунд диалога", "共 %d 轮问答步骤".loc(1))
            assertEquals("2 раунда диалога", "共 %d 轮问答步骤".loc(2))
            assertEquals("5 раундов диалога", "共 %d 轮问答步骤".loc(5))
            assertEquals("1 требует внимания", "1 待关注".loc)
            assertEquals("3 требуют внимания", "3 待关注".loc)
            assertEquals("1 вопрос", "%d 个问题".loc(1))
            assertEquals("2 вопроса", "%d 个问题".loc(2))
            assertEquals("5 вопросов", "%d 个问题".loc(5))
            assertEquals("Отправить 1 коммит", "推送 %d 个未推送的提交".loc(1))
            assertEquals("Отправить 3 коммита", "推送 %d 个未推送的提交".loc(3))
            assertEquals("1 застряла", "%d 项卡住".loc(1))
            assertEquals("1 ждёт @verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("2 ждут @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("Агенту на ПК", "发给电脑上的 AI Agent".loc)
            assertEquals("Изменения", "本会话改动".loc)
            assertEquals("До 12/20", "%s 过期".loc("12/20"))
            assertEquals("Больше", "更多".loc)
            assertEquals("1 мс", L10n.formatLatencyMs(1L))
            assertEquals("16 КБ", L10n.formatShortFileSize(16_000L))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("Каждый 1 час", "每 %d 小时".loc(1))
            assertEquals("Каждые 3 часа", "每 %d 小时".loc(3))
            assertEquals("Каждые 5 ч", "每 %d 小时".loc(5))
            assertEquals("4д 16ч", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("Gemini · 5 ч", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Неделя", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertNotEquals("RU Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertTrue("RU welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in RU alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("RU network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.RU, ruDict = emptyMap(), ruRules = emptyList()))

            // Spanish (es) — pluralization, patterns, quota, diagnostics, swarm
            L10n.setLanguagePreference("es")
            assertEquals("Ajustes", "设置".loc)
            assertEquals("Nuevo chat", "新建对话".loc)
            assertEquals("hace 3 min", "3 分钟前".loc)
            assertEquals("1 archivo", "1 个文件".loc)
            assertEquals("12 archivos", "12 个文件".loc)
            assertEquals("1 chat", "%d 个会话".loc(1))
            assertEquals("4 chats", "%d 个会话".loc(4))
            assertEquals("1 espacio de trabajo", "%d 个工作区".loc(1))
            assertEquals("3 espacios de trabajo", "%d 个工作区".loc(3))
            assertEquals("1 agente", "%d 只工蜂".loc(1))
            assertEquals("2 agentes", "%d 只工蜂".loc(2))
            assertEquals("1 fallido", "1 失败".loc)
            assertEquals("2 fallidos", "2 失败".loc)
            assertEquals("1 omitido", "1 跳过".loc)
            assertEquals("Texto y 1 archivo listos · Elige destino", "文本与 %d 个文件待投递 · 选择去向".loc(1))
            assertEquals("1 pregunta", "%d 个问题".loc(1))
            assertEquals("Hacer push de 1 commit pendiente", "推送 %d 个未推送的提交".loc(1))
            assertEquals("1 atascada", "%d 项卡住".loc(1))
            assertEquals("Volver a probar y reconectar", "重新测速并重连".loc)
            assertEquals("Volver a probar endpoints", "智能重测端点".loc)
            assertEquals("Activo", "当前生效".loc)
            assertEquals("Cambios", "本会话改动".loc)
            assertEquals("1 GB (predet.)", "1 GB（默认）".loc)
            assertEquals("1/2 listas", "已完成 %1\$d/%2\$d".loc(1, 2))
            assertEquals("Esperando respuesta", "等待回复".loc)
            assertEquals("Pregunta lateral", "旁路提问".loc)
            assertEquals("Agregar", "添加".loc)
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("Cada vie 17:00", com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("0 17 * * 5"))
            assertEquals("Cada 1 hora", "每 %d 小时".loc(1))
            assertEquals("Cada 3 horas", "每 %d 小时".loc(3))
            assertEquals("4d 16h", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Semanal", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertNotEquals("ES Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertTrue("ES welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in ES alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("ES network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.ES, esDict = emptyMap(), esRules = emptyList()))

            // German (de) — pluralization, patterns, quota, diagnostics, swarm
            L10n.setLanguagePreference("de")
            assertEquals("Einstellungen", "设置".loc)
            assertEquals("Neuer Chat", "新建对话".loc)
            assertEquals("vor 3 Min.", "3 分钟前".loc)
            assertEquals("1 Datei", "1 个文件".loc)
            assertEquals("12 Dateien", "12 个文件".loc)
            assertEquals("1 Chat", "%d 个会话".loc(1))
            assertEquals("4 Chats", "%d 个会话".loc(4))
            assertEquals("1 Workspace", "%d 个工作区".loc(1))
            assertEquals("Jede Stunde", "每 %d 小时".loc(1))
            assertEquals("Alle 3 Std.", "每 %d 小时".loc(3))
            assertEquals("4 T 16 Std.", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 Std. 42 Min.", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Stimme", "语音".loc)
            assertEquals("Sprache", "语言".loc)
            assertNotEquals("DE Voice and Language must not collide", "语音".loc, "语言".loc)
            assertEquals("Änderungen", "本会话改动".loc)
            assertEquals("Wabe", "蜂巢".loc)
            assertEquals("Wartet auf Antwort", "等待回复".loc)
            assertEquals("1 offenes Thema", "%d 个话题进行中".loc(1))
            assertEquals("2 Themen offen", "%d 个话题进行中".loc(2))
            assertEquals("1 Beitrag", "%d 条消息".loc(1))
            assertEquals("2 Beiträge", "%d 条消息".loc(2))
            assertEquals("1 Frage", "%d 个问题".loc(1))
            assertEquals("1 Task", "%d 后台".loc(1))
            assertEquals("3 Tasks", "%d 后台".loc(3))
            assertEquals("Host hinzufügen", "添加新主机".loc)
            assertEquals("1 lokalen Commit pushen", "推送 %d 个未推送的提交".loc(1))
            assertEquals("1 wartet auf @verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("2 warten auf @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("Benachrichtigungen", "通知权限".loc)
            assertEquals("Dateilimits", "文件传输限额".loc)
            assertEquals("Update & Neustart", "确认升级并重启".loc)
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("Gemini · 5 Std.", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Woche", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertNotEquals("DE Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("DE Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertTrue("DE welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in DE alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("DE network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.DE, deDict = emptyMap(), deRules = emptyList()))

            // Merged queue attachment labels, timeout/error/alert classifiers, and swarm labels for RU/ES/DE
            val ruQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.RU)
            assertEquals("Изображение", ruQ.image)
            assertEquals("Документ", ruQ.document)
            val esQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.ES)
            assertEquals("Imagen", esQ.image)
            assertEquals("Documento", esQ.document)
            val deQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.DE)
            assertEquals("Bild", deQ.image)
            assertEquals("Dokument", deQ.document)

            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Тайм-аут шлюза или нестабильная связь"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Tiempo de espera del gateway o enlace inestable"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Netzwerkverbindung unterbrochen oder Zeitüberschreitung"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Сетевое соединение прервано или истекло время ожидания").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Conexión de red interrumpida o tiempo agotado").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Netzwerkverbindung unterbrochen oder Zeitüberschreitung").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Файл превышает лимит ретранслятора 64 МБ").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Файл превышает лимит релея 64 МБ").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("El archivo supera el límite de 64 MB del relé").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("El archivo supera el límite de 64 MB de retransmisión").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("El archivo supera el límite de 64 MB del relay").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Datei überschreitet 64-MB-Relay-Limit").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.REQUEST_REJECTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(
                    statusCode = 403,
                    mgyError = null,
                    rawMessage = "Магазин расширений отключён администратором вашей организации"
                ).category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.REQUEST_REJECTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(
                    statusCode = 403,
                    mgyError = null,
                    rawMessage = "Der Marketplace wurde von deinem Organisationsadministrator deaktiviert"
                ).category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(
                    statusCode = 403,
                    mgyError = null,
                    rawMessage = "Доступ к файлу ограничен"
                ).category
            )

            // TokenBookEquivalent decimal comma, isSingle, no doubled nouns, DE weak declension
            val historyDecimal = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 4_910_000L,
                    totalTokens = 4_910_000L
                )
            )
            L10n.setLanguagePreference("ru")
            val ruEq = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("RU book eq should use decimal comma: ${ruEq.formattedCount}", ruEq.formattedCount.contains(','))
            assertTrue("RU period should be lowercase in parens: ${ruEq.sentence}", ruEq.sentence.contains("(за 7 дн.)"))

            val historyGutenberg = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 4_500_000_000L,
                    totalTokens = 4_500_000_000L
                )
            )
            L10n.setLanguagePreference("es")
            val esGutenberg = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyGutenberg, nowMs = 0L)!!
            assertEquals("Tokens (Últimos 7d) ≈ 1 archivo de Project Gutenberg", esGutenberg.sentence)
            val historyHalf = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 12_500L,
                    totalTokens = 12_500L
                )
            )
            val esHalf = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyHalf, nowMs = 0L)!!
            assertEquals("0,5", esHalf.formattedCount)
            assertEquals("ejemplares de", esHalf.unit)

            L10n.setLanguagePreference("de")
            val deWiki = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyGutenberg, nowMs = 86_400_000L)!!
            assertTrue("DE Wikipedia must use weak declension: ${deWiki.sentence}", deWiki.sentence.contains("englischen Wikipedia"))
            val historyArxiv = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 28_000_000_000L,
                    totalTokens = 28_000_000_000L
                )
            )
            val deArxiv = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyArxiv, nowMs = 86_400_000L)!!
            assertTrue("DE arXiv must not double Archiv: ${deArxiv.sentence}", deArxiv.sentence.contains("1 Wissenschaftsarchiv von arXiv"))
            L10n.setLanguagePreference("es")
            val esArxiv = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyArxiv, nowMs = 86_400_000L)!!
            assertTrue("ES arXiv must not double Archivo: ${esArxiv.sentence}", esArxiv.sentence.contains("1 archivo científico de arXiv"))

            // Zero medical calques / false friends across ru, es, de dictionaries
            val ruCalqueRe = Regex("\\b(капсул|пилюл)\\w*", RegexOption.IGNORE_CASE)
            val esBanRe = Regex("\\b(píldor|cápsul|reprobar|demoni|consulta lateral|añadir)\\w*", RegexOption.IGNORE_CASE)
            val deBanRe = Regex("(pille|kapsel|sub-agent|\\bhive\\b)", RegexOption.IGNORE_CASE)
            for ((k, v) in L10n.dictRuForTest()) {
                assertFalse("RU banned calque in [$k]: $v", ruCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictEsForTest()) {
                assertFalse("ES banned term in [$k]: $v", esBanRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictDeForTest()) {
                assertFalse("DE banned term in [$k]: $v", deBanRe.containsMatchIn(v))
            }
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Ошибка выполнения")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Требуется одобрение")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Aprobación pendiente")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Genehmigung erforderlich")
            )
            assertEquals("28 мин", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.RU))
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.ES))
            assertEquals("28 Min.", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.DE))
            assertEquals("Воркер", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.RU))
            assertEquals("Agente", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.ES))
            assertEquals("Worker", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.DE))

            // 11-tier font scale options (90%..130% in 5% steps + 150% / 175%) and localized labels
            assertEquals(11, com.antigravity.mobile.data.service.PreferencesManager.FONT_SIZE_SCALE_STEPS.size)
            assertEquals(0.90f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("compact"), 0.0001f)
            assertEquals(0.88f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("compact"), 0.0001f)
            assertEquals(0.95f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale95"), 0.0001f)
            assertEquals(0.94f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale95"), 0.0001f)
            assertEquals(1.00f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("standard"), 0.0001f)
            assertEquals(1.00f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("default"), 0.0001f)
            assertEquals(1.05f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale105"), 0.0001f)
            assertEquals(1.04f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale105"), 0.0001f)
            assertEquals(1.10f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale110"), 0.0001f)
            assertEquals(1.08f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale110"), 0.0001f)
            assertEquals(1.15f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("comfortable"), 0.0001f)
            assertEquals(1.12f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("comfortable"), 0.0001f)
            assertEquals(1.20f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale120"), 0.0001f)
            assertEquals(1.16f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale120"), 0.0001f)
            assertEquals(1.25f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale125"), 0.0001f)
            assertEquals(1.20f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale125"), 0.0001f)
            assertEquals(1.30f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("large"), 0.0001f)
            assertEquals(1.24f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("large"), 0.0001f)
            assertEquals(1.50f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale150"), 0.0001f)
            assertEquals(1.40f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale150"), 0.0001f)
            assertEquals(1.75f, com.antigravity.mobile.data.service.PreferencesManager.bodyScaleFactor("scale175"), 0.0001f)
            assertEquals(1.60f, com.antigravity.mobile.data.service.PreferencesManager.codeScaleFactor("scale175"), 0.0001f)
            assertEquals("150%", com.antigravity.mobile.ui.components.localizedFontSizeSummary("scale150"))
            assertEquals("175%", com.antigravity.mobile.ui.components.localizedFontSizeSummary("scale175"))
            L10n.setLanguagePreference("en")
            assertEquals("Large (130%)", "大号 (130%)".loc)
            L10n.setLanguagePreference("ja")
            assertEquals("大きめ (130%)", "大号 (130%)".loc)
            L10n.setLanguagePreference("tr")
            assertEquals("Büyük (%130)", "大号 (130%)".loc)
            L10n.setLanguagePreference("ru")
            assertEquals("Очень крупный (130%)", "大号 (130%)".loc)
            L10n.setLanguagePreference("de")
            assertEquals("Sehr groß (130%)", "大号 (130%)".loc)

            // French (fr) — 0/1 singularization, patterns, quota, units, diagnostics, swarm, book equiv
            L10n.setLanguagePreference("fr")
            assertEquals("Paramètres", "设置".loc)
            assertEquals("Nouveau chat", "新建对话".loc)
            assertEquals("Grand (130 %)", "大号 (130%)".loc)
            assertEquals("1 Go (par défaut)", "1 GB（默认）".loc)
            assertEquals("Actif", "当前生效".loc)
            assertEquals("Modifications", "本会话改动".loc)
            assertEquals("Ruche", "蜂巢".loc)
            assertEquals("Voix", "语音".loc)
            assertEquals("Langue", "语言".loc)
            assertNotEquals("FR Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("FR Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("FR Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertEquals("il y a 3 min", "3 分钟前".loc)
            assertEquals("0 fichier", "0 个文件".loc)
            assertEquals("1 fichier", "1 个文件".loc)
            assertEquals("12 fichiers", "12 个文件".loc)
            assertEquals("0 discussion", "%d 个会话".loc(0))
            assertEquals("1 discussion", "%d 个会话".loc(1))
            assertEquals("4 discussions", "%d 个会话".loc(4))
            assertEquals("1 espace de travail", "%d 个工作区".loc(1))
            assertEquals("3 espaces de travail", "%d 个工作区".loc(3))
            assertEquals("1 agent", "%d 只工蜂".loc(1))
            assertEquals("2 agents", "%d 只工蜂".loc(2))
            assertEquals("Chaque heure", "每 %d 小时".loc(1))
            assertEquals("Toutes les 3 heures", "每 %d 小时".loc(3))
            assertEquals("1 question", "%d 个问题".loc(1))
            assertEquals("1 tâche", "%d 后台".loc(1))
            assertEquals("3 tâches", "%d 后台".loc(3))
            assertEquals("Envoyer à l'Agent IA (PC)", "发给电脑上的 AI Agent".loc)
            assertEquals("Pousser 1 commit non envoyé", "推送 %d 个未推送的提交".loc(1))
            assertEquals("1 bloquée", "%d 项卡住".loc(1))
            assertEquals("16 Ko", L10n.formatShortFileSize(16_000L))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4j 16h", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3h 42min", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Hebdo", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertTrue("FR welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in FR alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("FR network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.FR, frDict = emptyMap(), frRules = emptyList()))

            // Indonesian (id) — legacy "in" normalization, patterns, quota, diagnostics
            L10n.setLanguagePreference("id")
            assertEquals("Pengaturan", "设置".loc)
            assertEquals("Obrolan Baru", "新建对话".loc)
            assertEquals("Besar (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (Default)", "1 GB（默认）".loc)
            assertEquals("Aktif", "当前生效".loc)
            assertEquals("Sarang", "蜂巢".loc)
            assertEquals("Suara", "语音".loc)
            assertEquals("Bahasa", "语言".loc)
            assertNotEquals("ID Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("ID Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertEquals("3 mnt lalu", "3 分钟前".loc)
            assertEquals("12 file", "12 个文件".loc)
            assertEquals("4 obrolan", "%d 个会话".loc(4))
            assertEquals("Setiap 3 jam", "每 %d 小时".loc(3))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 hr 16 jam", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 jam 42 mnt", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5 jam", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Mingguan", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertTrue("ID welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in ID alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("ID network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.ID, idDict = emptyMap(), idRules = emptyList()))

            // Thai (th) — patterns, quota, Thai script guard in AIAssistCache
            L10n.setLanguagePreference("th")
            assertEquals("การตั้งค่า", "设置".loc)
            assertEquals("แชทใหม่", "新建对话".loc)
            assertEquals("ใหญ่ (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (ค่าเริ่มต้น)", "1 GB（默认）".loc)
            assertEquals("กำลังใช้งาน", "当前生效".loc)
            assertEquals("รังผึ้ง", "蜂巢".loc)
            assertEquals("เสียง", "语音".loc)
            assertEquals("ภาษา", "语言".loc)
            assertNotEquals("TH Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("TH Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertEquals("3 นาทีที่แล้ว", "3 分钟前".loc)
            assertEquals("12 ไฟล์", "12 个文件".loc)
            assertEquals("4 แชท", "%d 个会话".loc(4))
            assertEquals("ทุก 3 ชั่วโมง", "每 %d 小时".loc(3))
            assertEquals("38.4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86.0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 วัน 16 ชม.", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 ชม. 42 นาที", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5 ชม.", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · รายสัปดาห์", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertFalse("Pure Thai step detail must not be re-translated", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("กำลังตรวจสอบไฟล์การตั้งค่าในเวิร์กสเปซ"))
            assertTrue("English step detail should be translated for Thai", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("Inspecting workspace configuration files"))
            assertTrue("TH welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in TH alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("TH network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.TH, thDict = emptyMap(), thRules = emptyList()))

            // Merged queue attachment labels, timeout/error/alert classifiers, swarm, book equiv, zero medical calques for FR/ID/TH
            val frQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.FR)
            assertEquals("Image", frQ.image)
            assertEquals("Document", frQ.document)
            val idQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.ID)
            assertEquals("Gambar", idQ.image)
            assertEquals("Dokumen", idQ.document)
            val thQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.TH)
            assertEquals("รูปภาพ", thQ.image)
            assertEquals("เอกสาร", thQ.document)

            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Connexion réseau interrompue ou expirée"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Koneksi jaringan terputus atau waktu tunggu habis"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("การเชื่อมต่อเครือข่ายขาดหายหรือหมดเวลา"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Connexion réseau interrompue ou expirée").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Koneksi jaringan terputus atau waktu tunggu habis").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("การเชื่อมต่อเครือข่ายขาดหายหรือหมดเวลา").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Le fichier dépasse la limite relais de 64 Mo").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("File melebihi batas relay 64 MB").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("ไฟล์เกินขีดจำกัดรีเลย์ 64 MB").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Accès au fichier restreint").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Akses file dibatasi").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "จำกัดสิทธิ์การเข้าถึงไฟล์").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Approbation requise")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Perlu persetujuan")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "ต้องอนุมัติ")
            )
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.FR))
            assertEquals("28 mnt", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.ID))
            assertEquals("28 นาที", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.TH))
            assertEquals("Agent", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.FR))
            assertEquals("Pekerja", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.ID))
            assertEquals("เวิร์กเกอร์", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.TH))

            // TokenBookEquivalent FR elision + decimal comma, ID decimal comma, TH dot decimal
            L10n.setLanguagePreference("fr")
            val frArxiv = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyArxiv, nowMs = 86_400_000L)!!
            assertTrue("FR arXiv must use elision d'arXiv without doubling: ${frArxiv.sentence}", frArxiv.sentence.contains("d'arXiv"))
            val frDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("FR book eq should use decimal comma: ${frDec.formattedCount}", frDec.formattedCount.contains(','))
            L10n.setLanguagePreference("id")
            val idDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("ID book eq should use decimal comma: ${idDec.formattedCount}", idDec.formattedCount.contains(','))
            L10n.setLanguagePreference("th")
            val thDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("TH book eq should use decimal dot: ${thDec.formattedCount}", thDec.formattedCount.contains('.'))

            // Zero medical pill/capsule calques across fr, id, th, pt-BR, ko, ja, tr dictionaries
            val frCalqueRe = Regex("\\b(pilul|gélul|capsul)\\w*", RegexOption.IGNORE_CASE)
            val idCalqueRe = Regex("\\b(pil|kapsul)\\b", RegexOption.IGNORE_CASE)
            val thCalqueRe = Regex("(แคปซูล|เม็ดยา)")
            val ptBRCalqueRe = Regex("\\b(pílul|cápsul)\\w*", RegexOption.IGNORE_CASE)
            val koCalqueRe = Regex("(캡슐|알약)")
            val jaCalqueRe = Regex("(カプセル|ピル)")
            val trCalqueRe = Regex("\\bkapsül\\w*", RegexOption.IGNORE_CASE)
            for ((k, v) in L10n.dictFrForTest()) {
                assertFalse("FR medical calque in [$k]: $v", frCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictIdForTest()) {
                assertFalse("ID medical calque in [$k]: $v", idCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictThForTest()) {
                assertFalse("TH medical calque in [$k]: $v", thCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictPtBRForTest()) {
                assertFalse("pt-BR medical calque in [$k]: $v", ptBRCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictKoForTest()) {
                assertFalse("KO medical calque in [$k]: $v", koCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictJaForTest()) {
                assertFalse("JA medical calque in [$k]: $v", jaCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictTrForTest()) {
                assertFalse("TR medical calque in [$k]: $v", trCalqueRe.containsMatchIn(v))
            }

            // Italian (it) — singular/plural, patterns, quota, units, diagnostics, swarm, book equiv
            L10n.setLanguagePreference("it")
            assertEquals("Impostazioni", "设置".loc)
            assertEquals("Nuova chat", "新建对话".loc)
            assertEquals("Grande (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (predef.)", "1 GB（默认）".loc)
            assertEquals("Attivo", "当前生效".loc)
            assertEquals("Modifiche", "本会话改动".loc)
            assertEquals("Alveare", "蜂巢".loc)
            assertEquals("Voce", "语音".loc)
            assertEquals("Lingua", "语言".loc)
            assertNotEquals("IT Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("IT Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("IT Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertEquals("3 min fa", "3 分钟前".loc)
            assertEquals("1 file", "1 个文件".loc)
            assertEquals("12 file", "12 个文件".loc)
            assertEquals("1 chat", "%d 个会话".loc(1))
            assertEquals("4 chat", "%d 个会话".loc(4))
            assertEquals("1 spazio di lavoro", "%d 个工作区".loc(1))
            assertEquals("3 spazi di lavoro", "%d 个工作区".loc(3))
            assertEquals("1 agente", "%d 只工蜂".loc(1))
            assertEquals("2 agenti", "%d 只工蜂".loc(2))
            assertEquals("Ogni ora", "每 %d 小时".loc(1))
            assertEquals("Ogni 3 ore", "每 %d 小时".loc(3))
            assertEquals("1 domanda", "%d 个问题".loc(1))
            assertEquals("3 domande", "%d 个问题".loc(3))
            assertEquals("1 in bg", "%d 后台".loc(1))
            assertEquals("3 in bg", "%d 后台".loc(3))
            assertEquals("Su", "上一级".loc)
            assertEquals("Fidati", "信任".loc)
            assertEquals("Non fissare", "取消置顶".loc)
            assertEquals("Assistente AI", "智能辅助".loc)
            assertEquals("Cronologia token", "Token 历史".loc)
            assertEquals("Filtro eventi", "订阅事件过滤".loc)
            assertEquals("Invia test push", "发送测试推送".loc)
            assertEquals("Invia 1 commit locale", "推送 %d 个未推送的提交".loc(1))
            assertEquals("Invia 3 commit locali", "推送 %d 个未推送的提交".loc(3))
            assertEquals("1 bloccato", "%d 项卡住".loc(1))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4g 16h", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3h 42min", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Settimana", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertTrue("IT welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in IT alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("IT network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.IT, itDict = emptyMap(), itRules = emptyList()))

            // Polish (pl) — strict 3-form CLDR cardinal plurals (1 / 2-4 / 0,5,12,21 / 22), patterns, quota, diagnostics
            L10n.setLanguagePreference("pl")
            assertEquals("Ustawienia", "设置".loc)
            assertEquals("Nowy czat", "新建对话".loc)
            assertEquals("Duży (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (domyślny)", "1 GB（默认）".loc)
            assertEquals("Aktywny", "当前生效".loc)
            assertEquals("Zmiany", "本会话改动".loc)
            assertEquals("Ul", "蜂巢".loc)
            assertEquals("Głos", "语音".loc)
            assertEquals("Język", "语言".loc)
            assertNotEquals("PL Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("PL Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("PL Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertNotEquals("PL Overview and Review must not collide", "概览".loc, "审核".loc)
            assertEquals("Recenzja", "审核".loc)
            assertEquals("Commit", "提交".loc)
            assertEquals("Commit i push", "提交并推送".loc)
            assertEquals("Domyślny (brama)", "跟随网关默认".loc)
            assertEquals("Filtr zdarzeń", "订阅事件过滤".loc)
            assertEquals("Wyślij test push", "发送测试推送".loc)
            assertEquals("Szukaj czatów i projektów...", "搜索会话或工作区...".loc)
            assertEquals("Wymagaj akceptacji (sandbox)", "请求审批 (沙箱)".loc)
            assertEquals("Turbo (bez sandboxa)", "全自动 (无沙箱)".loc)
            assertEquals("Turbo (bez sandboxa)", "Turbo 全自动 (无沙箱)".loc)
            assertEquals("3 min temu", "3 分钟前".loc)
            assertEquals("1 plik", "1 个文件".loc)
            assertEquals("2 pliki", "2 个文件".loc)
            assertEquals("4 pliki", "4 个文件".loc)
            assertEquals("5 plików", "5 个文件".loc)
            assertEquals("12 plików", "12 个文件".loc)
            assertEquals("21 plików", "21 个文件".loc)
            assertEquals("22 pliki", "22 个文件".loc)
            assertEquals("0 czatów", "%d 个会话".loc(0))
            assertEquals("1 czat", "%d 个会话".loc(1))
            assertEquals("2 czaty", "%d 个会话".loc(2))
            assertEquals("4 czaty", "%d 个会话".loc(4))
            assertEquals("5 czatów", "%d 个会话".loc(5))
            assertEquals("12 czatów", "%d 个会话".loc(12))
            assertEquals("21 czatów", "%d 个会话".loc(21))
            assertEquals("22 czaty", "%d 个会话".loc(22))
            assertEquals("1 przestrzeń robocza", "%d 个工作区".loc(1))
            assertEquals("3 przestrzenie robocze", "%d 个工作区".loc(3))
            assertEquals("5 przestrzeni roboczych", "%d 个工作区".loc(5))
            assertEquals("21 przestrzeni roboczych", "%d 个工作区".loc(21))
            assertEquals("Co godzinę", "每 %d 小时".loc(1))
            assertEquals("Co 3 godz.", "每 %d 小时".loc(3))
            assertEquals("1 pytanie", "%d 个问题".loc(1))
            assertEquals("3 pytania", "%d 个问题".loc(3))
            assertEquals("5 pytań", "%d 个问题".loc(5))
            assertEquals("Wypchnij 1 niewysłany commit", "推送 %d 个未推送的提交".loc(1))
            assertEquals("Wypchnij 3 niewysłane commity", "推送 %d 个未推送的提交".loc(3))
            assertEquals("Wypchnij 5 niewysłanych commitów", "推送 %d 个未推送的提交".loc(5))
            assertEquals("1 czeka na @verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("2 czekają na @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 d 16 godz.", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 godz. 42 min", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Tydzień", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertTrue("PL welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in PL alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("PL network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.PL, plDict = emptyMap(), plRules = emptyList()))

            // Merged queue attachment labels, timeout/error/alert classifiers, swarm, book equiv, zero medical calques for IT/PL
            val itQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.IT)
            assertEquals("Immagine", itQ.image)
            assertEquals("Documento", itQ.document)
            val plQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.PL)
            assertEquals("Obraz", plQ.image)
            assertEquals("Dokument", plQ.document)

            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Connessione di rete interrotta o scaduta"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Połączenie sieciowe przerwane lub przekroczono czas oczekiwania"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Przekroczono czas odpowiedzi bramy lub niestabilne połączenie"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Polecenie dotarło na serwer, ale upłynął limit czasu odpowiedzi (504)"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Connessione di rete interrotta o scaduta").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Połączenie sieciowe przerwane lub przekroczono czas oczekiwania").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Il file supera il limite Relay di 64 MB").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Plik przekracza limit 64 MB dla Relay").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Accesso al file limitato").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Ograniczony dostęp do pliku").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Approvazione richiesta")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Wymagane zatwierdzenie")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Errore di esecuzione")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Błąd wykonania")
            )
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.IT))
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.PL))
            assertEquals("Agente", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.IT))
            assertEquals("Agent", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.PL))

            // TokenBookEquivalent IT elision + decimal comma, PL × + decimal comma
            val historyBritannica = com.antigravity.mobile.data.model.TokenHistoryResponse(
                summary = com.antigravity.mobile.data.model.TokenHistorySummary(
                    last7dTokens = 55_000_000L,
                    totalTokens = 55_000_000L
                )
            )
            L10n.setLanguagePreference("it")
            val itBrit = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyBritannica, nowMs = 0L)!!
            assertTrue("IT Britannica must use elision dell' without space: ${itBrit.sentence}", itBrit.sentence.contains("dell'Encyclopædia Britannica"))
            val itDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("IT book eq should use decimal comma: ${itDec.formattedCount}", itDec.formattedCount.contains(','))
            L10n.setLanguagePreference("pl")
            val plArxiv = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyArxiv, nowMs = 86_400_000L)!!
            assertTrue("PL arXiv should use × without doubling: ${plArxiv.sentence}", plArxiv.sentence.contains("1× archiwum naukowego arXiv"))
            val plDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("PL book eq should use decimal comma: ${plDec.formattedCount}", plDec.formattedCount.contains(','))

            val itCalqueRe = Regex("\\b(pillol|capsul)\\w*", RegexOption.IGNORE_CASE)
            val plCalqueRe = Regex("\\b(pigułk|kapsułk)\\w*", RegexOption.IGNORE_CASE)
            for ((k, v) in L10n.dictItForTest()) {
                assertFalse("IT medical calque in [$k]: $v", itCalqueRe.containsMatchIn(v))
            }
            for ((k, v) in L10n.dictPlForTest()) {
                assertFalse("PL medical calque in [$k]: $v", plCalqueRe.containsMatchIn(v))
            }

            // Arabic (ar) — strict 6-form CLDR cardinal plurals (0 / 1 / 2 / 3-10 / 11-99 / 100+), Western digits 0-9, RTL, Arabic script guard
            L10n.setLanguagePreference("ar")
            assertTrue("Arabic must enable RTL flag", L10n.isRtl)
            assertEquals("الإعدادات", "设置".loc)
            assertEquals("محادثة جديدة", "新建对话".loc)
            assertEquals("كبير (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (افتراضي)", "1 GB（默认）".loc)
            assertEquals("نشط", "当前生效".loc)
            assertEquals("التغييرات", "本会话改动".loc)
            assertEquals("الخلية", "蜂巢".loc)
            assertEquals("الصوت", "语音".loc)
            assertEquals("اللغة", "语言".loc)
            assertNotEquals("AR Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("AR Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("AR Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertNotEquals("AR Overview and Review must not collide", "概览".loc, "审核".loc)
            assertEquals("منذ 3 د", "3 分钟前".loc)
            // 6-form CLDR Arabic plurals in patternRulesAr
            assertEquals("0 ملفات", "0 个文件".loc)
            assertEquals("ملف واحد", "1 个文件".loc)
            assertEquals("ملفان", "2 个文件".loc)
            assertEquals("3 ملفات", "3 个文件".loc)
            assertEquals("10 ملفات", "10 个文件".loc)
            assertEquals("11 ملفاً", "11 个文件".loc)
            assertEquals("99 ملفاً", "99 个文件".loc)
            assertEquals("100 ملف", "100 个文件".loc)
            assertEquals("103 ملفات", "103 个文件".loc)
            assertEquals("111 ملفاً", "111 个文件".loc)
            // 6-form CLDR Arabic plurals in L10n.format
            assertEquals("0 محادثات", "%d 个会话".loc(0))
            assertEquals("محادثة واحدة", "%d 个会话".loc(1))
            assertEquals("محادثتان", "%d 个会话".loc(2))
            assertEquals("5 محادثات", "%d 个会话".loc(5))
            assertEquals("12 محادثة", "%d 个会话".loc(12))
            assertEquals("100 محادثة", "%d 个会话".loc(100))
            assertEquals("105 محادثات", "%d 个会话".loc(105))
            assertEquals("مساحة عمل واحدة", "%d 个工作区".loc(1))
            assertEquals("مساحتا عمل", "%d 个工作区".loc(2))
            assertEquals("3 مساحات عمل", "%d 个工作区".loc(3))
            assertEquals("15 مساحة عمل", "%d 个工作区".loc(15))
            assertEquals("كل ساعة", "每 %d 小时".loc(1))
            assertEquals("كل ساعتين", "每 %d 小时".loc(2))
            assertEquals("كل 3 ساعات", "每 %d 小时".loc(3))
            assertEquals("كل 12 ساعة", "每 %d 小时".loc(12))
            assertEquals("سؤال واحد", "%d 个问题".loc(1))
            assertEquals("سؤالان", "%d 个问题".loc(2))
            assertEquals("5 أسئلة", "%d 个问题".loc(5))
            assertEquals("12 سؤالاً", "%d 个问题".loc(12))
            assertEquals("عنصر واحد بانتظار @verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("عنصران بانتظار @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            assertEquals("3 عناصر بانتظار @verifier", "%1\$d 项等待 @%2\$s".loc(3, "verifier"))
            assertEquals("11 عنصراً بانتظار @verifier", "%1\$d 项等待 @%2\$s".loc(11, "verifier"))
            // Western digits 0-9 locked under Arabic locale
            Locale.setDefault(Locale.forLanguageTag("ar-SA"))
            assertEquals("38.4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86.0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 ي 16 س", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 س 42 د", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · أسبوعي", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertFalse("Pure Arabic step detail must not be re-translated", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("جارٍ فحص ملفات الإعدادات في مساحة العمل"))
            assertTrue("English step detail should be translated for Arabic", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("Inspecting workspace configuration files"))
            assertTrue("AR welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in AR alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("AR network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.AR, arDict = emptyMap(), arRules = emptyList()))

            // Arabic merged queue labels, timeout/error/alert classifiers, swarm, book equiv, zero Eastern digits & zero medical calques
            val arQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.AR)
            assertEquals("صورة", arQ.image)
            assertEquals("مستند", arQ.document)
            assertEquals("، ", arQ.joiner)
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("انقطع اتصال الشبكة أو انتهت مهلته"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("انتهت مهلة البوابة أو الاتصال غير مستقر"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("انقطع اتصال الشبكة أو انتهت مهلته").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("يتجاوز الملف حد Relay البالغ 64 MB").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "الوصول إلى الملف مقيّد").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "يلزم الموافقة")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "خطأ في التنفيذ")
            )
            assertEquals("28 د", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.AR))
            assertEquals("عامل", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.AR))
            val arDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("AR book eq should use Western decimal dot: ${arDec.formattedCount}", arDec.formattedCount.contains('.'))

            val easternArabicDigitRe = Regex("[\u0660-\u0669\u06F0-\u06F9]")
            val arCalqueRe = Regex("(كبسول|حبة\\s*دواء|قرص\\s*دواء)")
            for ((k, v) in L10n.dictArForTest()) {
                assertFalse("Eastern Arabic digit in AR[$k]: $v", easternArabicDigitRe.containsMatchIn(v))
                assertFalse("AR medical calque in [$k]: $v", arCalqueRe.containsMatchIn(v))
            }

            // Ukrainian (uk) — 3-form CLDR cardinal plurals (one/few/many), decimal comma, zero Russianisms/Russian letters, zero medical calques
            L10n.setLanguagePreference("uk")
            assertFalse("Ukrainian must stay LTR", L10n.isRtl)
            assertEquals("Налаштування", "设置".loc)
            assertEquals("Новий чат", "新建对话".loc)
            assertEquals("Великий (130%)", "大号 (130%)".loc)
            assertEquals("1 ГБ (типово)", "1 GB（默认）".loc)
            assertEquals("Активний", "当前生效".loc)
            assertEquals("Зміни", "本会话改动".loc)
            assertEquals("Вулик", "蜂巢".loc)
            assertEquals("Голос", "语音".loc)
            assertEquals("Мова", "语言".loc)
            assertNotEquals("UK Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("UK Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("UK Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertNotEquals("UK Overview and Review must not collide", "概览".loc, "审核".loc)
            assertEquals("3 хв тому", "3 分钟前".loc)
            assertEquals("1 файл", "1 个文件".loc)
            assertEquals("2 файли", "2 个文件".loc)
            assertEquals("5 файлів", "5 个文件".loc)
            assertEquals("11 файлів", "11 个文件".loc)
            assertEquals("21 файл", "21 个文件".loc)
            assertEquals("22 файли", "22 个文件".loc)
            assertEquals("25 файлів", "25 个文件".loc)
            assertEquals("1 чат", "%d 个会话".loc(1))
            assertEquals("2 чати", "%d 个会话".loc(2))
            assertEquals("Чатів: 5", "%d 个会话".loc(5))
            assertEquals("Чатів: 11", "%d 个会话".loc(11))
            assertEquals("21 чат", "%d 个会话".loc(21))
            assertEquals("1 робочий простір", "%d 个工作区".loc(1))
            assertEquals("2 робочі простори", "%d 个工作区".loc(2))
            assertEquals("Робочих просторів: 5", "%d 个工作区".loc(5))
            assertEquals("Кожну 1 годину", "每 %d 小时".loc(1))
            assertEquals("Кожні 2 години", "每 %d 小时".loc(2))
            assertEquals("Кожні 5 год", "每 %d 小时".loc(5))
            assertEquals("1 чекає на @verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("2 чекають на @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            Locale.setDefault(Locale.forLanguageTag("uk-UA"))
            assertEquals("38,4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86,0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 д 16 год", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 год 42 хв", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5 год", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Тиждень", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertFalse("Pure Ukrainian step detail must not be re-translated", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("Перевірка файлів конфігурації робочого простору"))
            assertTrue("English step detail should be translated for Ukrainian", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("Inspecting workspace configuration files"))
            assertTrue("UK welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in UK alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("UK network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.UK, ukDict = emptyMap(), ukRules = emptyList()))

            val ukQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.UK)
            assertEquals("Зображення", ukQ.image)
            assertEquals("Документ", ukQ.document)
            assertEquals(", ", ukQ.joiner)
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Мережеве з'єднання перервано або час очікування вичерпано"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Перевищено час очікування шлюзу або нестабільне з'єднання"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Мережеве з'єднання перервано або час очікування вичерпано").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Файл перевищує ліміт Relay у 64 МБ").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Доступ до файлу обмежено").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Потрібне схвалення")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Помилка виконання")
            )
            assertEquals("28 хв", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.UK))
            assertEquals("Агент", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.UK))
            val ukDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("UK book eq should use decimal comma: ${ukDec.formattedCount}", ukDec.formattedCount.contains(','))
            assertEquals("Щотижня пн 09:00", com.antigravity.mobile.ui.components.AutomationCronHelper.humanSummary("0 9 * * 1"))

            val ukRussianCharRe = Regex("[ыэёъЫЭЁЪ]")
            val ukCalqueRe = Regex("\\b(пігулк|таблетк|капсул)\\w*", RegexOption.IGNORE_CASE)
            for ((k, v) in L10n.dictUkForTest()) {
                assertFalse("Russian character in UK[$k]: $v", ukRussianCharRe.containsMatchIn(v))
                assertFalse("UK medical calque in [$k]: $v", ukCalqueRe.containsMatchIn(v))
            }

            // Hebrew (he / iw) — RTL flag, hePlural, Western digits 0-9 locked under he-IL, regular comma, zero Eastern digits / medical calques
            L10n.setLanguagePreference("he")
            assertTrue("Hebrew must enable RTL flag", L10n.isRtl)
            assertEquals("הגדרות", "设置".loc)
            assertEquals("צ'אט חדש", "新建对话".loc)
            assertEquals("גדול (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (ברירת מחדל)", "1 GB（默认）".loc)
            assertEquals("פעיל", "当前生效".loc)
            assertEquals("שינויים", "本会话改动".loc)
            assertEquals("כוורת", "蜂巢".loc)
            assertEquals("קול", "语音".loc)
            assertEquals("שפה", "语言".loc)
            assertNotEquals("HE Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("HE Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("HE Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertNotEquals("HE Overview and Review must not collide", "概览".loc, "审核".loc)
            assertEquals("לפני 3 ד׳", "3 分钟前".loc)
            assertEquals("קובץ אחד", "1 个文件".loc)
            assertEquals("2 קבצים", "2 个文件".loc)
            assertEquals("5 קבצים", "5 个文件".loc)
            assertEquals("שיחה אחת", "%d 个会话".loc(1))
            assertEquals("2 שיחות", "%d 个会话".loc(2))
            assertEquals("5 שיחות", "%d 个会话".loc(5))
            assertEquals("סביבת עבודה אחת", "%d 个工作区".loc(1))
            assertEquals("3 סביבות עבודה", "%d 个工作区".loc(3))
            assertEquals("כל שעה", "每 %d 小时".loc(1))
            assertEquals("כל שעתיים", "每 %d 小时".loc(2))
            assertEquals("כל 4 שעות", "每 %d 小时".loc(4))
            assertEquals("שאלה אחת", "%d 个问题".loc(1))
            assertEquals("5 שאלות", "%d 个问题".loc(5))
            assertEquals("פריט אחד ממתין ל-@verifier", "%1\$d 项等待 @%2\$s".loc(1, "verifier"))
            assertEquals("3 ממתינים ל-@verifier", "%1\$d 项等待 @%2\$s".loc(3, "verifier"))
            Locale.setDefault(Locale.forLanguageTag("he-IL"))
            assertEquals("38.4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86.0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 י׳ 16 ש׳", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 ש׳ 42 ד׳", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5h", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · שבועי", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertFalse("Pure Hebrew step detail must not be re-translated", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("בודק את קובצי התצורה של סביבת העבודה"))
            assertTrue("English step detail should be translated for Hebrew", com.antigravity.mobile.data.service.AIAssistCache.needsStepDetailTranslation("Inspecting workspace configuration files"))
            assertTrue("HE welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in HE alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("HE network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.HE, heDict = emptyMap(), heRules = emptyList()))

            val heQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.HE)
            assertEquals("תמונה", heQ.image)
            assertEquals("מסמך", heQ.document)
            assertEquals(", ", heQ.joiner)
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("חיבור הרשת נקטע או שפג הזמן הקצוב"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("פג הזמן הקצוב לשער או קישור לא יציב"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("חיבור הרשת נקטע או שפג הזמן הקצוב").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("הקובץ חורג ממגבלת 64 MB של Relay").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "גישה לקובץ מוגבלת").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "נדרש אישור")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "שגיאת ביצוע")
            )
            assertEquals("28 ד׳", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.HE))
            assertEquals("סוכן", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.HE))
            val heDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("HE book eq should use Western decimal dot: ${heDec.formattedCount}", heDec.formattedCount.contains('.'))
            assertFalse("HE book title should use Hebrew quotes rather than guillemets: ${heDec.bookTitle}", heDec.bookTitle.contains('«') || heDec.bookTitle.contains('»'))
            assertTrue("HE book eq multiplier should be LRI-isolated: ${heDec.sentence}", heDec.sentence.contains("\u2066${heDec.formattedCount}${heDec.unit}\u2069"))
            val heDesktopBar = "桌面端 Antigravity %1\$d%% · CLI %2\$d%%".loc(65, 35)
            assertEquals("\u2066Antigravity\u2069 לשולחן עבודה \u206665%\u2069 · \u2066CLI 35%\u2069", heDesktopBar)

            val heForbiddenGlyphRe = Regex("[\u0660-\u0669\u06F0-\u06F9\u060C]")
            val heCalqueRe = Regex("(גלול|כמוס|קפסול)")
            for ((k, v) in L10n.dictHeForTest()) {
                assertFalse("Eastern digit or Arabic comma in HE[$k]: $v", heForbiddenGlyphRe.containsMatchIn(v))
                assertFalse("HE medical calque in [$k]: $v", heCalqueRe.containsMatchIn(v))
            }

            // Malay (ms) — authentic Malaysian Bahasa Melayu, LTR, Western decimal dot, zero medical calques
            L10n.setLanguagePreference("ms")
            assertFalse("Malay must stay LTR", L10n.isRtl)
            assertEquals("Tetapan", "设置".loc)
            assertEquals("Sembang Baharu", "新建对话".loc)
            assertEquals("Besar (130%)", "大号 (130%)".loc)
            assertEquals("1 GB (Lalai)", "1 GB（默认）".loc)
            assertEquals("Aktif", "当前生效".loc)
            assertEquals("Perubahan", "本会话改动".loc)
            assertEquals("Sarang", "蜂巢".loc)
            assertEquals("Suara", "语音".loc)
            assertEquals("Bahasa", "语言".loc)
            assertNotEquals("MS Voice and Language must not collide", "语音".loc, "语言".loc)
            assertNotEquals("MS Ignore and Skip must not collide", "忽略".loc, "跳过".loc)
            assertNotEquals("MS Attention and Action Required must not collide", "待处理".loc, "待确认".loc)
            assertNotEquals("MS Overview and Review must not collide", "概览".loc, "审核".loc)
            assertEquals("3 min lalu", "3 分钟前".loc)
            assertEquals("12 fail", "12 个文件".loc)
            assertEquals("3 sembang", "%d 个会话".loc(3))
            assertEquals("2 ruang kerja", "%d 个工作区".loc(2))
            assertEquals("Setiap 4 jam", "每 %d 小时".loc(4))
            assertEquals("2 menunggu @verifier", "%1\$d 项等待 @%2\$s".loc(2, "verifier"))
            Locale.setDefault(Locale.forLanguageTag("ms-MY"))
            assertEquals("38.4K", com.antigravity.mobile.ui.components.formatTokensCompact(38_400L))
            assertEquals("86.0%", L10n.formatPercent(86.0, decimals = 1))
            assertEquals("4 hr 16 jam", L10n.localizeResetFriendly("4d 16h"))
            assertEquals("3 jam 42 min", L10n.localizeResetFriendly("3h 42m"))
            assertEquals("Gemini · 5 jam", L10n.localizeQuotaTitle("Gemini · 5h"))
            assertEquals("Gemini · Mingguan", L10n.localizeQuotaTitle("Gemini · Weekly"))
            assertTrue("MS welcome subtitle should contain real newline", "本地反重力 AI Agent 移动伴侣\n随时随地监控任务状态、下发指令".loc.contains('\n'))
            assertFalse("No iOS mention in MS alert sound text", "跟随 iOS 系统提示音".loc.contains("iOS"))
            assertFalse("MS network hint must not mention TUN", "**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）".loc.contains("TUN"))
            assertEquals("Settings", L10n.translateWithFallback("设置", L10n.AppLang.MS, msDict = emptyMap(), msRules = emptyList()))

            val msQ = com.antigravity.mobile.ui.viewmodel.mergedQueueAttachmentLabels(L10n.AppLang.MS)
            assertEquals("Imej", msQ.image)
            assertEquals("Dokumen", msQ.document)
            assertEquals(", ", msQ.joiner)
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Sambungan rangkaian terputus atau tamat masa"))
            assertTrue(com.antigravity.mobile.ui.viewmodel.isTimeoutOrDispatchedMessage("Get laluan tamat masa atau pautan tidak stabil"))
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.NETWORK_UNAVAILABLE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Sambungan rangkaian terputus atau tamat masa").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.PAYLOAD_TOO_LARGE,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose("Fail melebihi had Relay 64 MB").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.ErrorCategory.FILE_ACCESS_RESTRICTED,
                com.antigravity.mobile.data.service.ErrorDiagnostics.diagnose(403, null, "Akses fail dihadkan").category
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ACTION,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Kelulusan diperlukan")
            )
            assertEquals(
                com.antigravity.mobile.data.service.AlertSoundCategory.ERROR,
                com.antigravity.mobile.data.service.NotificationSoundOption.classifyAlertCategory(null, null, "Ralat pelaksanaan")
            )
            assertEquals("28 min", com.antigravity.mobile.ui.components.SwarmHiveEngine.formatLocalizedDurationSec(28 * 60L, L10n.AppLang.MS))
            assertEquals("Pekerja", com.antigravity.mobile.ui.components.localizedSwarmRole("worker", L10n.AppLang.MS))
            val msDec = com.antigravity.mobile.data.model.TokenBookEquivalent.resolve(historyDecimal, nowMs = 86_400_000L * 3L)!!
            assertTrue("MS book eq should use decimal dot: ${msDec.formattedCount}", msDec.formattedCount.contains('.'))

            val msCalqueRe = Regex("\\b(kapsul|pil)\\b", RegexOption.IGNORE_CASE)
            for ((k, v) in L10n.dictMsForTest()) {
                assertFalse("MS medical calque in [$k]: $v", msCalqueRe.containsMatchIn(v))
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testShareCardPresetsPushBadgesAlertTitleAndHomeViewParityAcross20Locales() {
        val prevLocale = Locale.getDefault()
        val cjkRegex = Regex("""[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff]""")
        val allPrefs = listOf("zh", "zh-Hant", "en", "ja", "ko", "de", "es", "fr", "id", "it", "pl", "ar", "uk", "he", "ms", "pt-BR", "ru", "th", "tr", "vi")
        val nonZhPrefs = listOf("en", "ja", "ko", "de", "es", "fr", "id", "it", "pl", "ar", "uk", "he", "ms", "pt-BR", "ru", "th", "tr", "vi")
        try {
            // 1. ShareCardTheme / ThemePreset name & description must localize without Chinese leaks
            for (pref in nonZhPrefs) {
                L10n.setLanguagePreference(pref)
                for (preset in com.antigravity.mobile.ui.theme.ThemePresetCatalog.curatedSkins) {
                    val localizedName = com.antigravity.mobile.ui.components.ShareCardTheme(preset).label
                    val localizedDesc = preset.description.loc
                    assertTrue("Blank preset name for $pref/${preset.id}", localizedName.isNotBlank())
                    assertTrue("Blank preset desc for $pref/${preset.id}", localizedDesc.isNotBlank())
                    if (pref != "ja") {
                        assertFalse("CJK leak in preset name ($pref/${preset.id}): $localizedName", cjkRegex.containsMatchIn(localizedName))
                        assertFalse("CJK leak in preset desc ($pref/${preset.id}): $localizedDesc", cjkRegex.containsMatchIn(localizedDesc))
                    }
                }
            }

            // 2. ExternalPushChannelType localizedBadgeText must never leak Chinese into non-ZH or Simplified into zh-Hant
            assertEquals("飞", com.antigravity.mobile.data.model.ExternalPushChannelType.FEISHU.localizedBadgeText(L10n.AppLang.ZH))
            assertEquals("钉", com.antigravity.mobile.data.model.ExternalPushChannelType.DINGTALK.localizedBadgeText(L10n.AppLang.ZH))
            assertEquals("飛", com.antigravity.mobile.data.model.ExternalPushChannelType.FEISHU.localizedBadgeText(L10n.AppLang.ZH_HANT))
            assertEquals("釘", com.antigravity.mobile.data.model.ExternalPushChannelType.DINGTALK.localizedBadgeText(L10n.AppLang.ZH_HANT))
            for (lang in L10n.AppLang.entries) {
                assertEquals("DC", com.antigravity.mobile.data.model.ExternalPushChannelType.DISCORD.localizedBadgeText(lang))
                assertEquals("SL", com.antigravity.mobile.data.model.ExternalPushChannelType.SLACK.localizedBadgeText(lang))
                if (lang == L10n.AppLang.ZH || lang == L10n.AppLang.ZH_HANT) continue
                val feishuBadge = com.antigravity.mobile.data.model.ExternalPushChannelType.FEISHU.localizedBadgeText(lang)
                val dingtalkBadge = com.antigravity.mobile.data.model.ExternalPushChannelType.DINGTALK.localizedBadgeText(lang)
                assertEquals("FS", feishuBadge)
                assertEquals("DT", dingtalkBadge)
            }

            // 2b. Non-zh-Hans dual-track External Push copy must mention Telegram/Discord/Slack/Webhook and never Bark/Feishu/DingTalk
            val intlPushCopyKeys = listOf(
                "Telegram、Discord、Slack 与 Webhook",
                "支持 Telegram、Discord、Slack 与通用 Webhook，配置以 0600 权限保存于本机网关"
            )
            for (pref in allPrefs) {
                if (pref == "zh") continue
                L10n.setLanguagePreference(pref)
                for (k in intlPushCopyKeys) {
                    val v = k.loc
                    assertTrue("Missing Telegram in $pref/$k -> $v", v.contains("Telegram"))
                    assertTrue("Missing Discord in $pref/$k -> $v", v.contains("Discord"))
                    assertTrue("Missing Slack in $pref/$k -> $v", v.contains("Slack"))
                    assertTrue("Missing Webhook in $pref/$k -> $v", v.contains("Webhook"))
                    assertFalse("Leaked Bark in $pref/$k -> $v", v.contains("Bark", ignoreCase = true))
                    assertFalse("Leaked Feishu in $pref/$k -> $v", v.contains("Feishu", ignoreCase = true) || v.contains("飞书") || v.contains("飛書"))
                    assertFalse("Leaked DingTalk in $pref/$k -> $v", v.contains("DingTalk", ignoreCase = true) || v.contains("钉钉") || v.contains("釘釘"))
                    if (pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak for $pref/$k -> $v", cjkRegex.containsMatchIn(v))
                    }
                }
            }

            // 3. SettingsSubpage.NOTIFICATION_ALERTS.title must stay 100% unified with "提醒内容".loc across all 14 locales
            // 4. Home View & Quota quick-toggle menu strings (c89d84ad) must translate cleanly across all 14 locales
            val homeViewKeys = listOf(
                "首页界面",
                "标题与配额",
                "列表展示",
                "列表分组",
                "状态筛选",
                "分支标签",
                "项目聚合",
                "开启后轻点卡片左下角项目图标可一键聚合筛选该项目的所有会话；关闭可避免打开对话时误触",
                "已归档",
                "首页大标题显示当前主机名",
                "开启后，首页顶部大标题将直接显示当前主机名称；关闭则显示 Multigravity。",
                "配额条匀速刻度针",
                "在首页点击搜索框左侧按钮，也可快速开关「列表分组」「状态筛选」「分支标签」「项目聚合」或查看「已归档」。"
            )
            for (pref in allPrefs) {
                L10n.setLanguagePreference(pref)
                assertEquals(
                    "NOTIFICATION_ALERTS title must match 提醒内容.loc for $pref",
                    "提醒内容".loc,
                    com.antigravity.mobile.ui.components.SettingsSubpage.NOTIFICATION_ALERTS.title
                )
                assertEquals(
                    "HOME_LIST subpage title must match 首页界面.loc for $pref",
                    "首页界面".loc,
                    com.antigravity.mobile.ui.components.SettingsSubpage.HOME_LIST.title
                )
                if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                    for (k in homeViewKeys) {
                        val v = k.loc
                        assertFalse("CJK leak for $pref/$k -> $v", cjkRegex.containsMatchIn(v))
                    }
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testFollowSystemCoversAll20SupportedLocalesAndFallsBackUnsupportedToEnglish() {
        val prevLocale = Locale.getDefault()
        try {
            L10n.setLanguagePreference("system")

            // All 20 supported languages must map to their native AppLang when system locale matches.
            val supportedCases = listOf(
                Locale.forLanguageTag("zh-CN") to L10n.AppLang.ZH,
                Locale.forLanguageTag("zh-SG") to L10n.AppLang.ZH,
                Locale.forLanguageTag("zh-Hans-TW") to L10n.AppLang.ZH,
                Locale.forLanguageTag("zh-TW") to L10n.AppLang.ZH_HANT,
                Locale.forLanguageTag("zh-HK") to L10n.AppLang.ZH_HANT,
                Locale.forLanguageTag("zh-MO") to L10n.AppLang.ZH_HANT,
                Locale.forLanguageTag("zh-Hant-US") to L10n.AppLang.ZH_HANT,
                Locale.forLanguageTag("en-US") to L10n.AppLang.EN,
                Locale.forLanguageTag("en-GB") to L10n.AppLang.EN,
                Locale.forLanguageTag("ja-JP") to L10n.AppLang.JA,
                Locale.forLanguageTag("tr-TR") to L10n.AppLang.TR,
                Locale.forLanguageTag("vi-VN") to L10n.AppLang.VI,
                Locale.forLanguageTag("ko-KR") to L10n.AppLang.KO,
                Locale.forLanguageTag("pt-BR") to L10n.AppLang.PT_BR,
                Locale.forLanguageTag("pt-PT") to L10n.AppLang.PT_BR,
                Locale.forLanguageTag("ru-RU") to L10n.AppLang.RU,
                Locale.forLanguageTag("es-ES") to L10n.AppLang.ES,
                Locale.forLanguageTag("de-DE") to L10n.AppLang.DE,
                Locale.forLanguageTag("fr-FR") to L10n.AppLang.FR,
                Locale.forLanguageTag("id-ID") to L10n.AppLang.ID,
                @Suppress("DEPRECATION") Locale("in", "ID") to L10n.AppLang.ID,
                Locale.forLanguageTag("th-TH") to L10n.AppLang.TH,
                Locale.forLanguageTag("it-IT") to L10n.AppLang.IT,
                Locale.forLanguageTag("pl-PL") to L10n.AppLang.PL,
                Locale.forLanguageTag("ar-SA") to L10n.AppLang.AR,
                Locale.forLanguageTag("uk-UA") to L10n.AppLang.UK,
                Locale.forLanguageTag("he-IL") to L10n.AppLang.HE,
                @Suppress("DEPRECATION") Locale("iw", "IL") to L10n.AppLang.HE,
                Locale.forLanguageTag("ms-MY") to L10n.AppLang.MS
            )
            assertEquals("Test cases must cover all 20 AppLang entries", L10n.AppLang.entries.toSet(), supportedCases.map { it.second }.toSet())
            for ((locale, expected) in supportedCases) {
                Locale.setDefault(locale)
                assertEquals("Locale ${locale.toLanguageTag()} should resolve to $expected", expected, L10n.currentLang)
            }

            // Any system language outside the 20-language list (including 3-letter codes sharing
            // 2-letter prefixes like kok-IN / jav, or unsupported RTL languages like fa-IR / ur-PK)
            // must strictly fall back to English (LTR).
            val unsupportedTags = listOf(
                "nl-NL", "sv-SE", "hi-IN", "kok-IN", "jav", "fi-FI", "cs-CZ",
                "fa-IR", "ur-PK", "bn-BD", "el-GR", "ro-RO", "hu-HU", "fil-PH"
            )
            for (tag in unsupportedTags) {
                Locale.setDefault(Locale.forLanguageTag(tag))
                assertEquals("Unsupported locale $tag must fall back to EN", L10n.AppLang.EN, L10n.currentLang)
                assertFalse("Unsupported locale $tag falling back to EN must stay LTR", L10n.isRtl)
                assertEquals("Settings", "设置".loc)
            }

            // Updated Appearance & Interface footer (without Language option) and tablet split-layout keys must be translated in all 20 locales.
            val appearanceAndSplitKeys = listOf(
                "调整外观模式与字号缩放，并按首页界面、对话界面与输入交互分别自定义体验。",
                "大屏双栏布局",
                "平板或宽屏下自动左右分栏，左侧常驻会话列表，右侧显示聊天工作区。",
                "展开侧边栏",
                "收起侧边栏"
            )
            val cjkRegex = Regex("[\\u4E00-\\u9FFF]")
            for ((locale, expectedLang) in supportedCases.distinctBy { it.second }) {
                Locale.setDefault(locale)
                for (key in appearanceAndSplitKeys) {
                    val localized = key.loc
                    assertTrue("Translation must be non-blank for $expectedLang/$key", localized.isNotBlank())
                    if (expectedLang != L10n.AppLang.ZH) {
                        assertNotEquals("Key must be localized for $expectedLang/$key", key, localized)
                    }
                    if (expectedLang != L10n.AppLang.ZH && expectedLang != L10n.AppLang.ZH_HANT && expectedLang != L10n.AppLang.JA) {
                        assertFalse("Translation must not leak CJK for $expectedLang/$key -> $localized", cjkRegex.containsMatchIn(localized))
                    }
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testAndroidPlatformLeakAndDemoModeLocalizationRegression() {
        val prevLocale = Locale.getDefault()
        try {
            // DE: no iPhone mention on Android, consistent 5 Std. vault scope, localized workflow label
            L10n.setLanguagePreference("de")
            val deGatewayUpdate = "「%s」将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。".loc("Mac")
            assertFalse("Android DE pack must not mention iPhone", deGatewayUpdate.contains("iPhone", ignoreCase = true))
            assertTrue("Android DE pack should mention Smartphone", deGatewayUpdate.contains("Smartphone"))
            assertEquals("5 Std. + Woche", "5h + 周限".loc)
            assertEquals("Nur 5 Std.", "仅 5h".loc)
            assertEquals("Testen & Beheben", "测试修复".loc)

            // AR / HE / IT / PL: no untranslated English "Demo Mode" leaks
            val demoModeKeys = listOf(
                "演示模式",
                "体验演示模式（无需连接电脑）",
                "体验演示模式",
                "没有安装网关？体验演示模式",
                "当前为演示模式，数据均为模拟，不会连接任何电脑。",
                "确定退出演示模式？",
                "退出演示模式",
                "将退出演示模式并回到欢迎页，演示数据会被清除。",
                "开启演示模式时，所有示例工程与会话均在设备本地离线生成，不会发起网络请求。",
                "请先完成配对，再分享文件到 Multigravity",
                "配对电脑网关（或进入演示模式）后，即可从桌面长按图标快速发起对话、拍照或扫描文稿。",
                "演示模式暂不支持实时语音通话，请发送文字或体验离线演示对话"
            )
            for (lang in listOf("ar", "he", "it", "pl")) {
                L10n.setLanguagePreference(lang)
                for (key in demoModeKeys) {
                    val localized = key.loc
                    assertFalse(
                        "Pack $lang must localize Demo Mode for key '$key' (got '$localized')",
                        localized.contains("Demo Mode", ignoreCase = true)
                    )
                }
            }

            // KO: no CJK corner bracket leakage
            L10n.setLanguagePreference("ko")
            val koGeminiHint = "前往「设置 → Gemini API 密钥」检查或重新填写个人密钥".loc
            assertFalse("KO pack must not contain CJK 「」 brackets", koGeminiHint.contains("「") || koGeminiHint.contains("」"))

            // TH: localized Workspace Hooks
            L10n.setLanguagePreference("th")
            assertEquals("Hooks เวิร์กสเปซ", "工作区 Hooks".loc)
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testTokenPosterLocalizationAll20Locales() {
        val prevLocale = Locale.getDefault()
        val posterKeys = listOf(
            "分享 Token 海报",
            "月面跃迁",
            "月面晴光",
            "仰望地球",
            "活跃天数",
            "用量峰值",
            "API 折算",
            "1 天"
        )
        val cjkRegex = Regex("[\\u4E00-\\u9FFF]")
        val easternArabicDigits = Regex("[\\u0660-\\u0669\\u06F0-\\u06F9]")
        val russianOnly = Regex("[ыэёъЫЭЁЪ]")
        val prefs = listOf(
            "zh", "zh-Hant", "en", "ja", "ko", "tr", "vi", "pt-BR", "ru", "es",
            "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
        )
        try {
            for (pref in prefs) {
                L10n.setLanguagePreference(pref)
                for (key in posterKeys) {
                    val v = key.loc
                    assertTrue("Blank poster key '$key' in $pref", v.isNotBlank())
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in $pref/$key -> $v", cjkRegex.containsMatchIn(v))
                    }
                    if (pref == "ar" || pref == "he") {
                        assertFalse("Eastern Arabic digits in $pref/$key -> $v", easternArabicDigits.containsMatchIn(v))
                    }
                    if (pref == "uk") {
                        assertFalse("Russian-only char in uk/$key -> $v", russianOnly.containsMatchIn(v))
                    }
                }
                val daysText = "%d 天".loc(128)
                assertTrue("Expected 128 in formatted days for $pref (got '$daysText')", daysText.contains("128"))
                if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                    assertFalse("CJK leak in $pref days -> $daysText", cjkRegex.containsMatchIn(daysText))
                }
            }

            // Plural forms for "%d 天" (Token Poster active days)
            L10n.setLanguagePreference("en")
            assertEquals("1 day", "%d 天".loc(1))
            assertEquals("5 days", "%d 天".loc(5))
            L10n.setLanguagePreference("ar")
            assertEquals("0 أيام", "%d 天".loc(0))
            assertEquals("يوم واحد", "%d 天".loc(1))
            assertEquals("يومان", "%d 天".loc(2))
            assertEquals("5 أيام", "%d 天".loc(5))
            assertEquals("14 يومًا", "%d 天".loc(14))
            assertEquals("100 يوم", "%d 天".loc(100))
            L10n.setLanguagePreference("he")
            assertEquals("יום 1", "%d 天".loc(1))
            assertEquals("יומיים", "%d 天".loc(2))
            assertEquals("5 ימים", "%d 天".loc(5))
            L10n.setLanguagePreference("ru")
            assertEquals("1 день", "%d 天".loc(1))
            assertEquals("2 дня", "%d 天".loc(2))
            assertEquals("12 дней", "%d 天".loc(12))
            L10n.setLanguagePreference("uk")
            assertEquals("1 день", "%d 天".loc(1))
            assertEquals("2 дні", "%d 天".loc(2))
            assertEquals("12 днів", "%d 天".loc(12))
            assertEquals("21 день", "%d 天".loc(21))
            L10n.setLanguagePreference("pl")
            assertEquals("1 dzień", "%d 天".loc(1))
            assertEquals("2 dni", "%d 天".loc(2))
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testGuestShareAndRtlLocalizationAll20Locales() {
        val prevLocale = Locale.getDefault()
        val guestShareKeys = listOf(
            "从此处分享对话",
            "创建对话分享链接",
            "仅从此轮及之后内容对访客可见",
            "授权有效期",
            "30 分钟",
            "1 小时",
            "2 小时 · 默认",
            "6 小时",
            "AI 仍会记得本会话前文",
            "访客界面不会展示此消息之前的记录，但对话模型上下文仍包含更早轮次；如前文含敏感密钥或私密信息，请勿直接分享。",
            "默认进入「请求审批」模式",
            "外链采用端到端加密，Agent 执行本地命令或改文件必须由你的手机审批；分享期间可点顶部「审批协作」调整权限，到期自动暂停或随时撤销。",
            "创建并复制链接",
            "已到期暂停",
            "一键延续 +2h",
            "仅围观",
            "围观",
            "审批协作",
            "Auto协作",
            "Turbo协作",
            "审批",
            "已到期暂停 · 等待延续",
            "访客仅围观",
            "访客可见",
            "当前处于高权限 · 确认恢复协作？",
            "分享中开启 Turbo 风险确认",
            "分享中切换 Auto 风险确认",
            "Turbo（全自动无沙箱）",
            "Auto（智能自动）",
            "• 访客发出的指令可能触发 Agent 不经审批直接执行本机终端命令或修改工作区外文件。",
            "• 访客发出的指令可能触发 Agent 在沙箱内自动读写文件或执行常规命令，无需逐条手机审批。",
            "• 请确保你完全信任该分享链接的持有者，并在旁实时关注协作过程；随时可在顶部栏切回「仅围观」或一键撤销。",
            "• 到期后若点击「一键延续」，权限将自动安全回落为「请求审批」。",
            "切回请求审批",
            "保持请求审批",
            "信任对方，继续协作",
            "信任对方，开 Turbo",
            "信任对方，切 Auto",
            "已创建分享链接（仅限同局域网访问）",
            "已创建并复制分享链接",
            "已切回请求审批并恢复协作",
            "已切换为仅围观模式",
            "已恢复访客协作模式",
            "已延续 +2 小时，权限已自动回落为「请求审批」",
            "已延续 +2 小时，原链接继续有效",
            "已撤销外链，访客访问立即终止",
            "当前电脑端网关版本暂不支持单对话分享，请升级 mgy 网关",
            "精修 Base URL",
            "切换隐私掩码",
            "SVG 预览",
            "图片预览",
            "附件图片",
            "Agent 图片",
            "附件预览",
            "打开 PR"
        )
        val cjkRegex = Regex("[\\u4E00-\\u9FFF]")
        val easternArabicDigits = Regex("[\\u0660-\\u0669\\u06F0-\\u06F9]")
        val prefs = listOf(
            "zh", "zh-Hant", "en", "ja", "ko", "tr", "vi", "pt-BR", "ru", "es",
            "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms"
        )
        try {
            for (pref in prefs) {
                L10n.setLanguagePreference(pref)
                for (key in guestShareKeys) {
                    val v = key.loc
                    assertTrue("Blank key '$key' in $pref", v.isNotBlank())
                    if (pref != "zh" && pref != "zh-Hant" && pref != "ja") {
                        assertFalse("CJK leak in $pref/$key -> $v", cjkRegex.containsMatchIn(v))
                    }
                    if (pref == "ar" || pref == "he") {
                        assertFalse("Eastern Arabic digits in $pref/$key -> $v", easternArabicDigits.containsMatchIn(v))
                    }
                }
                val turnVisible = "仅从第 %d 轮起对访客可见".loc(3)
                assertTrue("Turn number missing in $pref -> $turnVisible", turnVisible.contains("3"))
                val divLabel = "从第 %d 轮起 · %s".loc(2, "访客可见".loc)
                assertTrue("Turn number missing in $pref divider -> $divLabel", divLabel.contains("2"))
                val errFmt = "创建分享失败: %s".loc("502")
                assertTrue("Error arg missing in $pref -> $errFmt", errFmt.contains("502"))
            }

            // Countdown must stay Western digits even under Arabic default locale
            Locale.setDefault(Locale.forLanguageTag("ar-EG"))
            val state = com.antigravity.mobile.data.model.GuestShareState(remainingSeconds = 3665)
            val countdown = state.formattedCountdown(state.receivedAtMs)
            assertEquals("1:01", countdown)

            // RTL directional phrasing checks & brand-neutral voice toggle copy
            val holdToTalkSubtitle = "在输入框左侧显示语音切换键，切换后按住长条零延迟说话，并记住上次的语音/键盘状态；键盘态自动隐藏框内重叠语音入口。"
            L10n.setLanguagePreference("ar")
            assertFalse("ar hold-to-talk hint must not say 'left' (يسار)", holdToTalkSubtitle.loc.contains("يسار"))
            assertFalse("ar floating hub hint must not say 'top-right'", "在聊天正文右上角悬浮显示运行状态胶囊，点击展开概览浮层，释放底部阅读空间。".loc.contains("العلوية اليمنى"))
            L10n.setLanguagePreference("he")
            assertFalse("he hold-to-talk hint must not say 'left' (משמאל)", holdToTalkSubtitle.loc.contains("משמאל"))
            L10n.setLanguagePreference("en")
            assertFalse("en hold-to-talk hint must not mention WeChat", holdToTalkSubtitle.loc.contains("WeChat", ignoreCase = true))
            L10n.setLanguagePreference("zh-Hant")
            assertFalse("zh-Hant hold-to-talk hint must not mention 微信", holdToTalkSubtitle.loc.contains("微信"))

            // Malay terminology check (no Pengemaskinian / Runtuhkan)
            L10n.setLanguagePreference("ms")
            assertTrue("ms speech polish should use Penghalusan", "LLM 口语精修（可选）".loc.contains("Penghalusan"))
            assertEquals("Kuncupkan", "收起".loc)
            assertEquals("Akses istimewa", "提权执行".loc)

            // Cross-platform linguistic & terminology regressions
            L10n.setLanguagePreference("es")
            assertEquals("Comprimido %s", "%s 压缩包".loc)
            L10n.setLanguagePreference("pt-BR")
            assertEquals("Compactado %s", "%s 压缩包".loc)
            assertEquals("Painel offline", "座舱离线".loc)
            assertEquals("Auto em sandbox", "离席沙箱放行".loc)
            L10n.setLanguagePreference("zh-Hant")
            assertEquals("螢幕關閉通話中", "息屏通话中".loc)
            L10n.setLanguagePreference("ja")
            assertEquals("ボイス", "语音音色".loc)
            L10n.setLanguagePreference("ko")
            assertEquals("음성", "语音音色".loc)
            L10n.setLanguagePreference("vi")
            assertEquals("Ánh Trăng", "月面晴光".loc)
            assertEquals("Nhảy Lên Trăng", "月面跃迁".loc)
            assertEquals("Tập lệnh Shell", "终端脚本".loc)
            assertEquals("Gateway Linux", "Linux 网关".loc)
            L10n.setLanguagePreference("pl")
            assertEquals("Puść: tekst · W górę: anuluj", "松开 转文字 · 上滑取消".loc)
            L10n.setLanguagePreference("de")
            assertEquals("LLM-Sprachkorrektur (Optional)", "LLM 口语精修（可选）".loc)
            assertEquals("Korrektur-Base-URL", "精修 Base URL".loc)
            assertEquals("2 Std. · Standard", "2 小时 · 默认".loc)
            L10n.setLanguagePreference("he")
            assertEquals("כיווץ", "收起".loc)
            assertEquals("שיתוף פוסטר טוקנים", "分享 Token 海报".loc)
            L10n.setLanguagePreference("ar")
            assertFalse("ar top overview badge hint must not say top-right", "将运行中任务与子代理状态融入顶栏右上角概览徽标，正文零遮挡，点击展开概览浮层。".loc.contains("أعلى اليمين"))
            L10n.setLanguagePreference("id")
            assertEquals("Kokpit Offline", "座舱离线".loc)
            assertEquals("Edit Alur Kerja", "编辑 Workflow".loc)

            // openai_mt provider name retains "compatible" across ES/FR/IT/PT-BR/PL/ID/TH
            val mtSpec = com.antigravity.mobile.data.service.AIAssistProviderSpec(id = "openai_mt")
            L10n.setLanguagePreference("es")
            assertEquals("MT compatible con OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("pt-BR")
            assertEquals("MT compatível com OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("fr")
            assertEquals("MT compatible OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("it")
            assertEquals("MT compatibile OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("pl")
            assertEquals("MT zgodny z OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("id")
            assertEquals("MT Kompatibel OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            L10n.setLanguagePreference("th")
            assertEquals("โมเดลแปลภาษาเข้ากันได้กับ OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(mtSpec))
            val openaiSpec = com.antigravity.mobile.data.service.AIAssistProviderSpec(id = "openai")
            assertEquals("API เข้ากันได้กับ OpenAI", com.antigravity.mobile.data.service.AIAssistCache.localizedProviderName(openaiSpec))
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testGithubReadmeUrlRoutesEveryLocaleToMatchingDoc() {
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile#readme",
            L10n.githubReadmeUrl(L10n.AppLang.EN)
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH.md",
            L10n.githubReadmeUrl(L10n.AppLang.ZH)
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_ZH_HANT.md",
            L10n.githubReadmeUrl(L10n.AppLang.ZH_HANT)
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_JA.md",
            L10n.githubReadmeUrl(L10n.AppLang.JA)
        )
        val urls = L10n.AppLang.values().map { L10n.githubReadmeUrl(it) }
        assertEquals("Every AppLang must map to a unique README URL", L10n.AppLang.values().size, urls.toSet().size)
        for (lang in L10n.AppLang.values()) {
            val url = L10n.githubReadmeUrl(lang)
            if (lang != L10n.AppLang.EN) {
                assertTrue(
                    "Non-English locale $lang should point to README_<LOCALE>.md, got $url",
                    url.startsWith("https://github.com/GHSaiMo/antigravity-mobile/blob/main/README_") && url.endsWith(".md")
                )
            }
        }
    }

    @Test
    fun testPostV139AuditRegressionsAndPluralsAcross20Locales() {
        val prevLocale = Locale.getDefault()
        try {
            // 1. "冷却中" (AccountQuotaWarmup cooldown badge) must be translated in all 19 non-ZH packs
            for (lang in L10n.AppLang.values()) {
                if (lang == L10n.AppLang.ZH) continue
                L10n.setLanguagePreference(L10n.assetCodeFor(lang)!!)
                val translated = "冷却中".loc
                assertNotEquals("冷却中 must not leak raw Simplified Chinese in $lang", "冷却中", translated)
                assertTrue("冷却中 must be non-blank in $lang", translated.isNotBlank())
            }

            // 2. "%d 次" (5h warmup daily cap 1/2/3) grammar in RU, UK, AR
            L10n.setLanguagePreference("ru")
            assertEquals("1 раз", "%d 次".loc(1))
            assertEquals("2 раза", "%d 次".loc(2))
            assertEquals("3 раза", "%d 次".loc(3))
            assertEquals("5 раз", "%d 次".loc(5))
            assertEquals("1 группа", "%d 个分组".loc(1))
            assertEquals("2 группы", "%d 个分组".loc(2))
            assertEquals("5 групп", "%d 个分组".loc(5))

            L10n.setLanguagePreference("uk")
            assertEquals("1 раз", "%d 次".loc(1))
            assertEquals("2 рази", "%d 次".loc(2))
            assertEquals("3 рази", "%d 次".loc(3))
            assertEquals("Мало на тиждень", "周额度偏低".loc)
            assertEquals("1 група", "%d 个分组".loc(1))
            assertEquals("2 групи", "%d 个分组".loc(2))
            assertEquals("5 груп", "%d 个分组".loc(5))

            L10n.setLanguagePreference("ar")
            assertEquals("مرة", "%d 次".loc(1))
            assertEquals("مرتان", "%d 次".loc(2))
            assertEquals("3 مرات", "%d 次".loc(3))
            assertEquals("مجموعة واحدة", "%d 个分组".loc(1))
            assertEquals("مجموعتان", "%d 个分组".loc(2))
            assertEquals("3 مجموعات", "%d 个分组".loc(3))
            assertEquals("الوكيل: ", "智能体: ".loc)
            assertEquals("إصابة التخزين المؤقت", "缓存命中".loc)
            assertTrue("ar warmup ≤5% must be LRI/PDI isolated", "安全护栏：周额度 ≤5% 或任务运行中自动跳过".loc.contains("\u2066≤5%\u2069"))
            assertTrue("ar warmup model must be LRI/PDI isolated", "轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池".loc.contains("\u2066Gemini 4 Hydrogen (Low)\u2069"))
            assertTrue("ar context ≥ 70% must be LRI/PDI isolated", "占用 < 70% 时隐藏顶栏胶囊，≥ 70% 自动恢复预警".loc.contains("\u2066≥ 70%\u2069"))
            assertTrue("ar /compact must be LRI/PDI isolated", "一键压缩 /compact".loc.contains("\u2066(/compact)\u2069"))

            L10n.setLanguagePreference("he")
            assertEquals("קבוצה אחת", "%d 个分组".loc(1))
            assertEquals("שתי קבוצות", "%d 个分组".loc(2))
            assertEquals("סוכן: ", "智能体: ".loc)
            assertTrue("he warmup ≤5% must be LRI/PDI isolated", "安全护栏：周额度 ≤5% 或任务运行中自动跳过".loc.contains("\u2066≤5%\u2069"))
            assertTrue("he warmup model must be LRI/PDI isolated", "轻量模型：Gemini 4 Hydrogen (Low) · 精准命中 5h 池".loc.contains("\u2066Gemini 4 Hydrogen (Low)\u2069"))
            assertTrue("he /compact must be LRI/PDI isolated", "一键压缩 /compact".loc.contains("\u2066(/compact)\u2069"))
            assertEquals("\u20663×\u2069", "%d 次".loc(3))

            L10n.setLanguagePreference("en")
            assertEquals("1 group", "%d 个分组".loc(1))
            assertEquals("3 groups", "%d 个分组".loc(3))
            assertEquals("WeChat Chat Archive · 1 item · 2 MB", "微信聊天记录 · %1\$d 项 · %2\$s".loc(1, "2 MB"))
            assertEquals("WeChat Chat Archive · 4 items · 2 MB", "微信聊天记录 · %1\$d 项 · %2\$s".loc(4, "2 MB"))

            // 3. Cross-locale terminology & leakage fixes
            L10n.setLanguagePreference("zh-Hant")
            assertEquals("快捷新建對話", "快捷新建会话".loc)
            assertEquals("臨時對話已清理", "临时会话已清理".loc)
            assertEquals("視窗執行中", "窗口运行中".loc)

            L10n.setLanguagePreference("pt-BR")
            assertEquals("Arquivadas", "已归档".loc)
            assertEquals("Prosseguir", "确认执行 (Proceed)".loc)
            assertEquals("1 grupo", "%d 个分组".loc(1))

            L10n.setLanguagePreference("pl")
            assertEquals("Gałąź Git", "Git 分支".loc)
            assertEquals("Sterowanie z telefonu", "手机远程操控".loc)
            assertEquals("Zainstaluj przez AI na PC", "发给电脑 AI 一键安装网关".loc)
            assertEquals("1 grupa", "%d 个分组".loc(1))
            assertEquals("2 grupy", "%d 个分组".loc(2))

            L10n.setLanguagePreference("ko")
            assertEquals("mgy 게이트웨이", "mgy 网关".loc)
            assertEquals("진행", "确认执行 (Proceed)".loc)

            L10n.setLanguagePreference("vi")
            assertEquals("Tiếp tục", "确认执行 (Proceed)".loc)
            assertEquals("Bàn làm việc Web & PWA", "网页工作台与 PWA".loc)

            L10n.setLanguagePreference("de")
            assertEquals("Auto (Intelligent)", "Auto（智能自动）".loc)
            assertEquals("1 Gruppe", "%d 个分组".loc(1))
            assertEquals("An PC senden", "发送到电脑".loc)

            L10n.setLanguagePreference("it")
            assertEquals("Senza finestra 5h", "无 5h 窗口".loc)

            // 4. Issue #270: 20-locale permission labels (Follow Global cue, Turbo anchor, CLI unsandboxed helper)
            val bareGlobal = Regex("^(Global|Globale|Globalny|Глобально)\\s*\\(Turbo\\)$", RegexOption.IGNORE_CASE)
            for (pref in listOf("en", "zh-Hant", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms")) {
                L10n.setLanguagePreference(pref)
                val follow = "跟随全局默认 (%s)".loc("Turbo")
                assertFalse("$pref must include Follow cue, got $follow", bareGlobal.matches(follow.trim()))
                val turbo = "Turbo 全自动 (无沙箱)".loc
                assertTrue("$pref Turbo label must contain Turbo, got $turbo", turbo.contains("Turbo"))
                assertTrue("$pref strict plain subtitle must be translated", "命令与文件修改前均需确认".loc.isNotBlank())
            }
            L10n.setLanguagePreference("de")
            assertEquals("Global folgen (Turbo)", "跟随全局默认 (%s)".loc("Turbo"))
            assertEquals("Smart Auto (Sandbox)", "智能自动 (沙箱)".loc)
            assertEquals("Turbo (ohne Sandbox)", "Turbo 全自动 (无沙箱)".loc)
            val cliUnsandboxed = com.antigravity.mobile.data.model.PermissionStateResponse(
                mode = "auto",
                source = "cli-settings",
                enableTerminalSandbox = false
            )
            assertFalse(cliUnsandboxed.showSandboxLabels)
            assertEquals("Smart Auto", cliUnsandboxed.localizedEffectiveLabel)
            assertEquals("Prüfung anfordern", com.antigravity.mobile.data.model.PermissionStateResponse.localizedLabel("strict", showSandbox = false))
            val desktopTurbo = com.antigravity.mobile.data.model.PermissionStateResponse(
                mode = "turbo",
                source = "local",
                enableTerminalSandbox = false
            )
            assertTrue(desktopTurbo.showSandboxLabels)

            // 5. Android direct update channel switcher & opt-in confirmation copy across 19 non-ZH packs
            for (pref in listOf("en", "zh-Hant", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms")) {
                L10n.setLanguagePreference(pref)
                assertNotEquals("$pref must translate 应用更新", "应用更新", "应用更新".loc)
                assertNotEquals("$pref must translate 切换至测试版通道", "切换至测试版通道", "切换至测试版通道".loc)
                assertNotEquals("$pref must translate 确认切换", "确认切换", "确认切换".loc)
                assertNotEquals("$pref must translate 检查更新", "检查更新", "检查更新".loc)
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }

    @Test
    fun testWorkspaceToolbarSortShortLabelsAndCollapseKeysAll20Locales() {
        val prevLocale = Locale.getDefault()
        try {
            val sortOrders = listOf(
                com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT,
                com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_LAST_PROMPT,
                com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED
            )
            // Every one of the 20 locales must return a non-blank short label for all 3 sort modes.
            for (lang in L10n.AppLang.entries) {
                for (order in sortOrders) {
                    val label = com.antigravity.mobile.ui.components.sortOrderShortLabel(order, lang)
                    assertTrue("sortOrderShortLabel($order, $lang) must be non-blank", label.isNotBlank())
                }
            }

            // Parity check with iOS Localizable.xcstrings (`sort.short.*`) and no verb/noun key collision.
            assertEquals("更新", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.ZH))
            assertEquals("提问", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_LAST_PROMPT, L10n.AppLang.ZH))
            assertEquals("手动", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED, L10n.AppLang.ZH))

            assertEquals("Updated", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.EN))
            assertEquals("Prompt", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_LAST_PROMPT, L10n.AppLang.EN))
            assertEquals("Manual", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_CREATED, L10n.AppLang.EN))

            assertEquals("Aktual.", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.DE))
            assertEquals("Mis à jour", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.FR))
            assertEquals("Actualiz.", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.ES))
            assertEquals("محدّث", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.AR))
            assertEquals("עודכן", com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.HE))

            L10n.setLanguagePreference("en")
            assertNotEquals("Short sort label must not reuse verb 更新 -> Update", "更新".loc, com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.EN))
            L10n.setLanguagePreference("de")
            assertNotEquals("Short sort label must not reuse verb 更新 -> Aktualisieren", "更新".loc, com.antigravity.mobile.ui.components.sortOrderShortLabel(com.antigravity.mobile.data.service.PreferencesManager.SORT_ORDER_RECENT, L10n.AppLang.DE))

            // 3-state collapse button labels ("全部展开" / "全部收起" / "展开" / "收起") exist across all 19 non-ZH packs.
            for (pref in listOf("en", "zh-Hant", "ja", "tr", "vi", "ko", "pt-BR", "ru", "es", "de", "fr", "id", "th", "it", "pl", "ar", "uk", "he", "ms")) {
                L10n.setLanguagePreference(pref)
                assertTrue("$pref 全部展开 must be non-blank", "全部展开".loc.isNotBlank())
                assertTrue("$pref 全部收起 must be non-blank", "全部收起".loc.isNotBlank())
                assertTrue("$pref 展开 must be non-blank", "展开".loc.isNotBlank())
                assertTrue("$pref 收起 must be non-blank", "收起".loc.isNotBlank())
                if (pref != "zh-Hant") {
                    assertNotEquals("$pref must translate 全部展开", "全部展开", "全部展开".loc)
                    assertNotEquals("$pref must translate 全部收起", "全部收起", "全部收起".loc)
                }
            }
        } finally {
            Locale.setDefault(prevLocale)
            L10n.setLanguagePreference("system")
        }
    }
}
