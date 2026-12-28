package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AppUpdateParserTest {

    @Test
    fun `isNewerVersion compares semantic versions accurately`() {
        assertTrue(AppUpdateParser.isNewerVersion("v1.2.7", "1.2.6"))
        assertTrue(AppUpdateParser.isNewerVersion("1.2.10", "1.2.9"))
        assertTrue(AppUpdateParser.isNewerVersion("1.3.0", "1.2.99"))
        assertTrue(AppUpdateParser.isNewerVersion("2.0", "1.9.9"))
        assertTrue(AppUpdateParser.isNewerVersion("1.2.7", "1.2.7-beta.1"))

        assertFalse(AppUpdateParser.isNewerVersion("1.2.6", "1.2.6"))
        assertFalse(AppUpdateParser.isNewerVersion("v1.2.6", "1.2.6"))
        assertFalse(AppUpdateParser.isNewerVersion("1.2.5", "1.2.6"))
        assertFalse(AppUpdateParser.isNewerVersion("1.2.7-beta.1", "1.2.7"))
        assertFalse(AppUpdateParser.isNewerVersion("", "1.2.6"))
        assertFalse(AppUpdateParser.isNewerVersion("invalid", "1.2.6"))
    }

    @Test
    fun `parseApkChecksum extracts apk filename and lowercase sha256`() {
        val sample = """
            F67CC2D455E1A24AAD0396A8720459EADC2269062BCBB8A58CB060C1C1EE8125  Multigravity-v1.2.6.apk
            5aba1bfe2e236edc399bfd9edac03a973edc9765f2db465bf7cc2861f75b6b42  multigravity-darwin-amd64.tar.gz
        """.trimIndent()

        val parsed = AppUpdateParser.parseApkChecksum(sample)
        assertNotNull(parsed)
        assertEquals("Multigravity-v1.2.6.apk", parsed!!.first)
        assertEquals(
            "f67cc2d455e1a24aad0396a8720459eadc2269062bcbb8a58cb060c1c1ee8125",
            parsed.second
        )
        assertEquals("1.2.6", AppUpdateParser.extractVersionFromApkFileName(parsed.first))
    }

    @Test
    fun `buildReleaseFromChecksums builds complete mirror fallback release`() {
        val checksums = """
            f67cc2d455e1a24aad0396a8720459eadc2269062bcbb8a58cb060c1c1ee8125  Multigravity-v1.2.7.apk
        """.trimIndent()

        val release = AppUpdateParser.buildReleaseFromChecksums(checksums, "## 更新日志\n- 新增应用内更新")
        assertNotNull(release)
        assertEquals("v1.2.7", release!!.tagName)
        assertEquals("1.2.7", release.versionName)
        assertEquals("Multigravity-v1.2.7.apk", release.apkFileName)
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk",
            release.directDownloadUrl
        )
        assertEquals(
            "https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk",
            release.mirrorDownloadUrl
        )
        assertTrue(release.mirrorDownloadUrls.contains("https://edgeone.gh-proxy.com/https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk"))
        assertTrue(release.mirrorDownloadUrls.contains("https://gh-proxy.org/https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk"))
        assertTrue(release.mirrorDownloadUrls.contains("https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk"))
        assertTrue(release.mirrorDownloadUrls.contains("https://ghproxy.net/https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk"))
        assertEquals(
            "f67cc2d455e1a24aad0396a8720459eadc2269062bcbb8a58cb060c1c1ee8125",
            release.expectedSha256
        )
        assertTrue(release.usedMirrorForCheck)
    }

    @Test
    fun `parseGitHubRelease parses latest release json, asset digest, and ignores prerelease`() {
        val json = """
            {
              "tag_name": "v1.2.7",
              "html_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.2.7",
              "draft": false,
              "prerelease": false,
              "body": "## 简体中文\n- 新增应用内检查更新\n\n---\n\n## English\n- Added in-app updater",
              "assets": [
                {
                  "name": "checksums.txt",
                  "size": 512,
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/checksums.txt"
                },
                {
                  "name": "Multigravity-v1.2.7.apk",
                  "size": 14680064,
                  "digest": "sha256:EBC7975D168A5927B05392F8970DD54D46334CC8D4CBAFC6D4887EC71CD479DF",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/Multigravity-v1.2.7.apk"
                }
              ]
            }
        """.trimIndent()

        val result = AppUpdateParser.parseGitHubRelease(json)
        assertNotNull(result)
        val (release, checksumsUrl) = result!!
        assertEquals("1.2.7", release.versionName)
        assertEquals(14680064L, release.sizeBytes)
        assertFalse(release.usedMirrorForCheck)
        assertEquals(
            "ebc7975d168a5927b05392f8970dd54d46334cc8d4cbafc6d4887ec71cd479df",
            release.expectedSha256
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/download/v1.2.7/checksums.txt",
            checksumsUrl
        )
        assertTrue(release.mirrorDownloadUrls.size >= 4)

        val zhNotes = AppUpdateParser.formatReleaseNotes(release.releaseNotes, preferChinese = true)
        assertTrue(zhNotes.contains("新增应用内检查更新"))
        assertFalse(zhNotes.contains("Added in-app updater"))

        val enNotes = AppUpdateParser.formatReleaseNotes(release.releaseNotes, preferChinese = false)
        assertTrue(enNotes.contains("Added in-app updater"))
        assertFalse(enNotes.contains("新增应用内检查更新"))

        // Japanese user with bilingual (ZH+EN) notes falls back to English, never Chinese
        val jaFallbackNotes = AppUpdateParser.formatReleaseNotes(
            release.releaseNotes,
            preferChinese = false,
            preferJapanese = true
        )
        assertTrue(jaFallbackNotes.contains("Added in-app updater"))
        assertFalse(jaFallbackNotes.contains("新增应用内检查更新"))

        // Trilingual notes select Japanese for JA, English (without JA) for EN, Chinese for ZH
        val trilingual = "## 简体中文\n- 中文说明\n\n---\n\n## English\n- English notes\n\n---\n\n## 日本語\n- 日本語ノート"
        assertTrue(AppUpdateParser.formatReleaseNotes(trilingual, preferChinese = false, preferJapanese = true).contains("日本語ノート"))
        val enOnly = AppUpdateParser.formatReleaseNotes(trilingual, preferChinese = false, preferJapanese = false)
        assertTrue(enOnly.contains("English notes"))
        assertFalse(enOnly.contains("日本語ノート"))
        assertFalse(enOnly.contains("中文说明"))

        val prereleaseJson = json.replace("\"prerelease\": false", "\"prerelease\": true")
        assertNull(AppUpdateParser.parseGitHubRelease(prereleaseJson))
    }

    @Test
    fun `formatReleaseNotes strips trilingual preamble and shows only active language`() {
        val realStyleNotes = """
            # 🚀 Multigravity v1.2.7

            > 🎉 **Multigravity iOS 版现已正式上架 [Apple App Store](https://apps.apple.com/app/id6835508934)！**
            >
            > 🎉 **Multigravity for iOS is officially available on the [App Store](https://apps.apple.com/app/id6835508934)!**
            >
            > 🎉 **Multigravity iOS 版は Apple App Store で正式配信中！**

            ---

            ## 🇨🇳 中文更新说明

            > ⚠️ **Android 升级提示**：自本版本起启用独立私有签名。
            > **存量 `v1.2.6` 用户**：请先卸载旧版再安装新版。

            ### ✨ 核心亮点与新特性

            - 🌍 **全端三语深度打磨**：
              - 支持自动协商语言。
            - 📦 **全端版本号对齐**：Android `1.2.7`。

            ---

            ## 🇺🇸 English Release Notes

            > ⚠️ **Android Upgrade Notice**: New private signing key.

            ### ✨ Highlights & New Features

            - 🌍 **Full Trilingual Polish**:
              - Automatic language negotiation.

            ---

            ## 🇯🇵 日本語リリースノート

            > ⚠️ **Android アップグレードのご案内**：新しい専用署名鍵を使用。

            - 🌍 **全クライアント 3 言語対応**：自動言語切替を追加。
        """.trimIndent()

        val zh = AppUpdateParser.formatReleaseNotes(realStyleNotes, preferChinese = true, preferJapanese = false)
        assertTrue(zh.contains("Android 升级提示"))
        assertTrue(zh.contains("全端三语深度打磨"))
        assertTrue(zh.contains("  · 支持自动协商语言。"))
        assertTrue(zh.contains("全端版本号对齐"))
        assertFalse(zh.contains("中文更新说明"))
        assertFalse(zh.contains("officially available"))
        assertFalse(zh.contains("正式配信中"))
        assertFalse(zh.contains("Apple App Store"))
        assertFalse(zh.contains("English Release Notes"))
        assertFalse(zh.contains("Full Trilingual Polish"))
        assertFalse(zh.contains("日本語リリースノート"))
        assertFalse(zh.contains("> "))

        val en = AppUpdateParser.formatReleaseNotes(realStyleNotes, preferChinese = false, preferJapanese = false)
        assertTrue(en.contains("Android Upgrade Notice"))
        assertTrue(en.contains("Full Trilingual Polish"))
        assertTrue(en.contains("  · Automatic language negotiation."))
        assertFalse(en.contains("English Release Notes"))
        assertFalse(en.contains("中文更新说明"))
        assertFalse(en.contains("全端三语深度打磨"))
        assertFalse(en.contains("日本語リリースノート"))
        assertFalse(en.contains("正式配信中"))

        val ja = AppUpdateParser.formatReleaseNotes(realStyleNotes, preferChinese = false, preferJapanese = true)
        assertTrue(ja.contains("Android アップグレードのご案内"))
        assertTrue(ja.contains("全クライアント 3 言語対応"))
        assertFalse(ja.contains("日本語リリースノート"))
        assertFalse(ja.contains("全端三语深度打磨"))
        assertFalse(ja.contains("Full Trilingual Polish"))
        assertFalse(ja.contains("officially available"))
    }

    @Test
    fun `formatReleaseNotes handles legacy preamble without chinese heading and strips markdown links`() {
        val legacyNotes = """
            - 修复连接稳定性，详情见 [官网](https://multigravity.app)

            ---

            ## English
            - Improved connection stability, see [Website](https://multigravity.app)
        """.trimIndent()

        val zh = AppUpdateParser.formatReleaseNotes(legacyNotes, preferChinese = true)
        assertEquals("• 修复连接稳定性，详情见 官网", zh)

        val en = AppUpdateParser.formatReleaseNotes(legacyNotes, preferChinese = false)
        assertEquals("• Improved connection stability, see Website", en)
    }

    @Test
    fun `parseGitHubAssetDigest validates sha256 format`() {
        assertEquals(
            "ebc7975d168a5927b05392f8970dd54d46334cc8d4cbafc6d4887ec71cd479df",
            AppUpdateParser.parseGitHubAssetDigest("sha256:EBC7975D168A5927B05392F8970DD54D46334CC8D4CBAFC6D4887EC71CD479DF")
        )
        assertNull(AppUpdateParser.parseGitHubAssetDigest("md5:123456"))
        assertNull(AppUpdateParser.parseGitHubAssetDigest("sha256:short"))
        assertNull(AppUpdateParser.parseGitHubAssetDigest(null))
    }

    @Test
    fun `formatReleaseNotes selects Turkish section and falls back to English when absent`() {
        val multiNotes = """
            ## 🇨🇳 简体中文
            - 新增土耳其语支持

            ## 🇺🇸 English
            - Added Turkish language support

            ## 🇹🇷 Türkçe Sürüm Notları
            - Türkçe dil desteği eklendi
        """.trimIndent()

        val tr = AppUpdateParser.formatReleaseNotes(multiNotes, preferChinese = false, preferTurkish = true)
        assertTrue(tr.contains("Türkçe dil desteği eklendi"))
        assertFalse(tr.contains("Added Turkish language support"))
        assertFalse(tr.contains("新增土耳其语支持"))

        val enOnlyNotes = """
            ## 🇨🇳 简体中文
            - 修复连接问题

            ## 🇺🇸 English
            - Fixed connection issue
        """.trimIndent()
        val trFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferTurkish = true)
        assertTrue(trFallback.contains("Fixed connection issue"))
        assertFalse(trFallback.contains("修复连接问题"))

        val ruEsDeNotes = """
            ## 🇺🇸 English
            - Added Russian, Spanish, and German

            ## 🇷🇺 Русский
            - Добавлена поддержка русского языка

            ## 🇪🇸 Español
            - Se añadió soporte para español

            ## 🇩🇪 Deutsch
            - Unterstützung für Deutsch hinzugefügt
        """.trimIndent()
        val ru = AppUpdateParser.formatReleaseNotes(ruEsDeNotes, preferChinese = false, preferRussian = true)
        assertTrue(ru.contains("поддержка русского языка"))
        assertFalse(ru.contains("soporte para español"))
        val es = AppUpdateParser.formatReleaseNotes(ruEsDeNotes, preferChinese = false, preferSpanish = true)
        assertTrue(es.contains("soporte para español"))
        assertFalse(es.contains("Deutsch hinzugefügt"))
        val de = AppUpdateParser.formatReleaseNotes(ruEsDeNotes, preferChinese = false, preferGerman = true)
        assertTrue(de.contains("Deutsch hinzugefügt"))
        assertFalse(de.contains("поддержка русского языка"))

        val frIdThNotes = """
            ## 🇺🇸 English
            - Added French, Indonesian, and Thai

            ## 🇫🇷 Français
            - Prise en charge du français ajoutée

            ## 🇮🇩 Bahasa Indonesia
            - Dukungan Bahasa Indonesia ditambahkan

            ## 🇹🇭 ภาษาไทย
            - เพิ่มการรองรับภาษาไทย
        """.trimIndent()
        val fr = AppUpdateParser.formatReleaseNotes(frIdThNotes, preferChinese = false, preferFrench = true)
        assertTrue(fr.contains("Prise en charge du français"))
        assertFalse(fr.contains("Bahasa Indonesia ditambahkan"))
        val id = AppUpdateParser.formatReleaseNotes(frIdThNotes, preferChinese = false, preferIndonesian = true)
        assertTrue(id.contains("Bahasa Indonesia ditambahkan"))
        assertFalse(id.contains("เพิ่มการรองรับภาษาไทย"))
        val th = AppUpdateParser.formatReleaseNotes(frIdThNotes, preferChinese = false, preferThai = true)
        assertTrue(th.contains("เพิ่มการรองรับภาษาไทย"))
        assertFalse(th.contains("Prise en charge du français"))

        // Missing FR/ID/TH section falls back to English, never Chinese
        val frFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferFrench = true)
        assertTrue(frFallback.contains("Fixed connection issue"))
        assertFalse(frFallback.contains("修复连接问题"))

        val itPlNotes = """
            ## 🇺🇸 English
            - Added Italian and Polish

            ## 🇮🇹 Italiano
            - Aggiunto supporto per l'italiano

            ## 🇵🇱 Polski
            - Dodano obsługę języka polskiego
        """.trimIndent()
        val it = AppUpdateParser.formatReleaseNotes(itPlNotes, preferChinese = false, preferItalian = true)
        assertTrue(it.contains("supporto per l'italiano"))
        assertFalse(it.contains("języka polskiego"))
        val pl = AppUpdateParser.formatReleaseNotes(itPlNotes, preferChinese = false, preferPolish = true)
        assertTrue(pl.contains("języka polskiego"))
        assertFalse(pl.contains("supporto per l'italiano"))

        // Missing IT/PL section falls back to English, never Chinese
        val itFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferItalian = true)
        assertTrue(itFallback.contains("Fixed connection issue"))
        assertFalse(itFallback.contains("修复连接问题"))
        val plFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferPolish = true)
        assertTrue(plFallback.contains("Fixed connection issue"))
        assertFalse(plFallback.contains("修复连接问题"))

        val arNotes = """
            ## 🇺🇸 English
            - Added Arabic with RTL support

            ## 🇸🇦 العربية
            - إضافة دعم اللغة العربية واتجاه RTL
        """.trimIndent()
        val ar = AppUpdateParser.formatReleaseNotes(arNotes, preferChinese = false, preferArabic = true)
        assertTrue(ar.contains("دعم اللغة العربية"))
        assertFalse(ar.contains("Added Arabic"))
        val arFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferArabic = true)
        assertTrue(arFallback.contains("Fixed connection issue"))
        assertFalse(arFallback.contains("修复连接问题"))

        val ukHeMsNotes = """
            ## 🇺🇸 English
            - Added Ukrainian, Hebrew (RTL), and Malay

            ## 🇺🇦 Українська
            - Додано підтримку української мови

            ## 🇮🇱 עברית
            - נוספה תמיכה בעברית ובכיוון RTL

            ## 🇲🇾 Bahasa Melayu
            - Menambah sokongan Bahasa Melayu
        """.trimIndent()
        val uk = AppUpdateParser.formatReleaseNotes(ukHeMsNotes, preferChinese = false, preferUkrainian = true)
        assertTrue(uk.contains("української мови"))
        assertFalse(uk.contains("תמיכה בעברית"))
        assertFalse(uk.contains("Bahasa Melayu"))
        val he = AppUpdateParser.formatReleaseNotes(ukHeMsNotes, preferChinese = false, preferHebrew = true)
        assertTrue(he.contains("תמיכה בעברית"))
        assertFalse(he.contains("української мови"))
        assertFalse(he.contains("Bahasa Melayu"))
        val ms = AppUpdateParser.formatReleaseNotes(ukHeMsNotes, preferChinese = false, preferMalay = true)
        assertTrue(ms.contains("sokongan Bahasa Melayu"))
        assertFalse(ms.contains("української мови"))
        assertFalse(ms.contains("תמיכה בעברית"))

        // Missing UK/HE/MS section falls back to English, never Chinese
        val ukFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferUkrainian = true)
        assertTrue(ukFallback.contains("Fixed connection issue"))
        assertFalse(ukFallback.contains("修复连接问题"))
        val heFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferHebrew = true)
        assertTrue(heFallback.contains("Fixed connection issue"))
        assertFalse(heFallback.contains("修复连接问题"))
        val msFallback = AppUpdateParser.formatReleaseNotes(enOnlyNotes, preferChinese = false, preferMalay = true)
        assertTrue(msFallback.contains("Fixed connection issue"))
        assertFalse(msFallback.contains("修复连接问题"))
    }

    @Test
    fun `isPreReleaseVersion distinguishes stable, prerelease, build metadata, and invalid strings`() {
        assertTrue(AppUpdateParser.isPreReleaseVersion("1.3.4-beta.4"))
        assertTrue(AppUpdateParser.isPreReleaseVersion("v1.3.4-beta.5"))
        assertTrue(AppUpdateParser.isPreReleaseVersion("1.3.4-rc.1"))
        assertTrue(AppUpdateParser.isPreReleaseVersion("1.3.4-beta.5+75"))

        assertFalse(AppUpdateParser.isPreReleaseVersion("1.3.3"))
        assertFalse(AppUpdateParser.isPreReleaseVersion("v1.3.4"))
        assertFalse(AppUpdateParser.isPreReleaseVersion("1.3.4+75"))
        assertFalse(AppUpdateParser.isPreReleaseVersion("1.3.4-"))
        assertFalse(AppUpdateParser.isPreReleaseVersion("beta"))
        assertFalse(AppUpdateParser.isPreReleaseVersion(""))
    }

    @Test
    fun `parseGitHubRelease parses rolling beta tag release and isolates stable channel`() {
        val betaJson = """
            {
              "tag_name": "beta",
              "html_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta",
              "draft": false,
              "prerelease": true,
              "body": "> 🧪 Rolling Beta Channel\n\n---\n\n## 🆕 `v1.3.4-beta.5` 新增更新（较 `beta.4`）\n- 修复 Beta 自动追更\n\n## 🇨🇳 简体中文累计亮点\n- 性能优化\n\n---\n\n## 🇺🇸 English Release Notes\n- Added Beta auto-update",
              "assets": [
                {
                  "name": "checksums.txt",
                  "size": 875,
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/checksums.txt"
                },
                {
                  "name": "Multigravity-v1.3.4-beta.5-unsigned.ipa",
                  "size": 18195129,
                  "digest": "sha256:813f9ed658035d99b11ef96d9e0c6397304570a4a46c0daf2201709e96856bf7",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.5-unsigned.ipa"
                },
                {
                  "name": "Multigravity-v1.3.4-beta.4.apk",
                  "size": 14000000,
                  "digest": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.4.apk"
                },
                {
                  "name": "Multigravity-v1.3.4-beta.5.apk",
                  "size": 14680064,
                  "digest": "sha256:5B61B5328C503F283DBB84B88E4A5135F936D8A631E8D25DC3F7AEC4A8EF7504",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.5.apk"
                }
              ]
            }
        """.trimIndent()

        // Stable-only parsing must reject prerelease payloads.
        assertNull(AppUpdateParser.parseGitHubRelease(betaJson))

        // Even a mis-flagged prerelease=false payload with a -beta version must be rejected on Stable.
        val misflaggedStable = betaJson.replace("\"prerelease\": true", "\"prerelease\": false")
        assertNull(AppUpdateParser.parseGitHubRelease(misflaggedStable, allowPrerelease = false))

        // Beta parsing extracts real SemVer from the highest APK asset while keeping rolling tag "beta".
        val parsed = AppUpdateParser.parseGitHubRelease(betaJson, allowPrerelease = true)
        assertNotNull(parsed)
        val (release, checksumsUrl) = parsed!!
        assertEquals("beta", release.tagName)
        assertEquals("1.3.4-beta.5", release.versionName)
        assertEquals("Multigravity-v1.3.4-beta.5.apk", release.apkFileName)
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.5.apk",
            release.directDownloadUrl
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta",
            release.releasePageUrl
        )
        assertEquals(
            "5b61b5328c503f283dbb84b88e4a5135f936d8a631e8d25dc3f7aec4a8ef7504",
            release.expectedSha256
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/checksums.txt",
            checksumsUrl
        )
        assertTrue(AppUpdateParser.isNewerVersion(release.versionName, "1.3.4-beta.4"))
        assertFalse(AppUpdateParser.isNewerVersion(release.versionName, "1.3.4-beta.5"))
        assertFalse(AppUpdateParser.isNewerVersion(release.versionName, "1.3.4"))

        // Release notes formatter captures both "新增更新" and "简体中文" sections without preamble or English.
        val zhNotes = AppUpdateParser.formatReleaseNotes(release.releaseNotes, preferChinese = true)
        assertTrue(zhNotes.contains("修复 Beta 自动追更"))
        assertTrue(zhNotes.contains("性能优化"))
        assertFalse(zhNotes.contains("Rolling Beta Channel"))
        assertFalse(zhNotes.contains("Added Beta auto-update"))

        val enNotes = AppUpdateParser.formatReleaseNotes(release.releaseNotes, preferChinese = false)
        assertTrue(enNotes.contains("Added Beta auto-update"))
        assertFalse(enNotes.contains("修复 Beta 自动追更"))

        // Rolling tag without versioned APK filename must fail closed instead of returning version="beta".
        val unversionedBetaJson = """
            {
              "tag_name": "beta",
              "draft": false,
              "prerelease": true,
              "assets": [
                {
                  "name": "app-release.apk",
                  "size": 1000000,
                  "digest": "sha256:5b61b5328c503f283dbb84b88e4a5135f936d8a631e8d25dc3f7aec4a8ef7504",
                  "browser_download_url": "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/app-release.apk"
                }
              ]
            }
        """.trimIndent()
        assertNull(AppUpdateParser.parseGitHubRelease(unversionedBetaJson, allowPrerelease = true))
    }

    @Test
    fun `buildReleaseFromChecksums supports rolling beta mirrors and blocks prerelease on stable`() {
        val betaChecksums = """
            813f9ed658035d99b11ef96d9e0c6397304570a4a46c0daf2201709e96856bf7  Multigravity-v1.3.4-beta.5-unsigned.ipa
            5b61b5328c503f283dbb84b88e4a5135f936d8a631e8d25dc3f7aec4a8ef7504  Multigravity-v1.3.4-beta.5.apk
            3859f57860810bd5db94e2c22470b00000000000000000000000000000000000  version.txt
        """.trimIndent()

        // Stable mirror fallback must never accept a pre-release APK.
        assertNull(AppUpdateParser.buildReleaseFromChecksums(betaChecksums))

        val betaRelease = AppUpdateParser.buildReleaseFromChecksums(
            checksumsText = betaChecksums,
            releaseNotes = "## 🆕 `v1.3.4-beta.5` 新增更新\n- 测试镜像兜底",
            releaseTagOverride = AppUpdateParser.BETA_RELEASE_TAG,
            allowPrerelease = true
        )
        assertNotNull(betaRelease)
        assertEquals("beta", betaRelease!!.tagName)
        assertEquals("1.3.4-beta.5", betaRelease.versionName)
        assertEquals("Multigravity-v1.3.4-beta.5.apk", betaRelease.apkFileName)
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.5.apk",
            betaRelease.directDownloadUrl
        )
        assertEquals(
            "https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta",
            betaRelease.releasePageUrl
        )
        assertTrue(
            betaRelease.mirrorDownloadUrls.contains(
                "https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/Multigravity-v1.3.4-beta.5.apk"
            )
        )
        assertTrue(
            AppUpdateParser.buildBetaChecksumsMirrorUrls().contains(
                "https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/beta/checksums.txt"
            )
        )

        val betaNoteUrls = AppUpdateParser.buildBetaReleaseNotesMirrorUrls("v1.3.4-beta.5")
        assertTrue(
            betaNoteUrls.contains(
                "https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/v1.3.4-beta.5/.github/prerelease_notes.md"
            )
        )
        assertTrue(
            betaNoteUrls.contains(
                "https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/beta/.github/prerelease_notes.md"
            )
        )
        assertFalse(betaNoteUrls.any { it.contains("/main/") })

        // Preferred filename matching fails closed when the target APK is absent.
        assertEquals(
            "5b61b5328c503f283dbb84b88e4a5135f936d8a631e8d25dc3f7aec4a8ef7504",
            AppUpdateParser.parseApkChecksum(betaChecksums, preferredFileName = "Multigravity-v1.3.4-beta.5.apk")?.second
        )
        assertNull(
            AppUpdateParser.parseApkChecksum(betaChecksums, preferredFileName = "Multigravity-v1.3.4-beta.6.apk")
        )
    }

    @Test
    fun `selectPreferredRelease tracks newer betas and seamlessly returns to stable`() {
        fun fakeRelease(tag: String, version: String) = AppReleaseInfo(
            tagName = tag,
            versionName = version,
            apkFileName = "Multigravity-v$version.apk",
            directDownloadUrl = "https://github.com/GHSaiMo/antigravity-mobile/releases/download/$tag/Multigravity-v$version.apk",
            mirrorDownloadUrl = "https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/$tag/Multigravity-v$version.apk",
            expectedSha256 = "a".repeat(64)
        )

        val stable133 = fakeRelease("v1.3.3", "1.3.3")
        val stable134 = fakeRelease("v1.3.4", "1.3.4")
        val stable135 = fakeRelease("v1.3.5", "1.3.5")
        val beta134b5 = fakeRelease("beta", "1.3.4-beta.5")

        // Beta 1.3.4-beta.5 > Stable 1.3.3 -> pick Beta.
        assertEquals(beta134b5, AppUpdateParser.selectPreferredRelease(stable133, beta134b5))
        // Stable 1.3.4 > Beta 1.3.4-beta.5 -> return to Stable!
        assertEquals(stable134, AppUpdateParser.selectPreferredRelease(stable134, beta134b5))
        // Stable 1.3.5 > Beta 1.3.4-beta.5 -> return to Stable!
        assertEquals(stable135, AppUpdateParser.selectPreferredRelease(stable135, beta134b5))
        // Equal versions prefer Stable.
        assertEquals(stable134, AppUpdateParser.selectPreferredRelease(stable134, fakeRelease("beta", "1.3.4")))
        // Single-sided fallback.
        assertEquals(beta134b5, AppUpdateParser.selectPreferredRelease(null, beta134b5))
        assertEquals(stable134, AppUpdateParser.selectPreferredRelease(stable134, null))
        assertNull(AppUpdateParser.selectPreferredRelease(null, null))
    }

    @Test
    fun `resolveEffectiveChannel honors explicit preference and auto-pins legacy beta installs`() {
        assertEquals(AppUpdateChannel.STABLE, AppUpdateChannel.fromPrefValue("stable"))
        assertEquals(AppUpdateChannel.BETA, AppUpdateChannel.fromPrefValue(" BETA "))
        assertNull(AppUpdateChannel.fromPrefValue(null))
        assertNull(AppUpdateChannel.fromPrefValue("nightly"))

        // Explicit persisted preference always wins over installed version suffix.
        assertEquals(
            AppUpdateChannel.BETA,
            AppUpdateParser.resolveEffectiveChannel("beta", "1.4.0")
        )
        assertEquals(
            AppUpdateChannel.STABLE,
            AppUpdateParser.resolveEffectiveChannel("stable", "1.4.0-beta.7")
        )

        // Unset preference derives from installed version and marks pre-release installs for auto-pinning.
        assertEquals(
            AppUpdateChannel.STABLE,
            AppUpdateParser.resolveEffectiveChannel(null, "1.3.9")
        )
        assertEquals(
            AppUpdateChannel.BETA,
            AppUpdateParser.resolveEffectiveChannel(null, "1.4.0-beta.7")
        )
        assertTrue(AppUpdateParser.shouldPersistAutoBetaChannel(null, "1.4.0-beta.7"))
        assertFalse(AppUpdateParser.shouldPersistAutoBetaChannel(null, "1.4.0"))
        assertFalse(AppUpdateParser.shouldPersistAutoBetaChannel("stable", "1.4.0-beta.7"))
        assertFalse(AppUpdateParser.shouldPersistAutoBetaChannel("beta", "1.4.0-beta.7"))
    }
}
