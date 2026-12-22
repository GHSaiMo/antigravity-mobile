package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LocalFileLinkRouterTest {

    @Test
    fun routesShadowrocketConfAndConfigExtensionsToDownloadAndPreview() {
        val confUri = "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = confUri,
                fileName = "claude_shadowrocket_v2.conf",
                displayTitle = "claude_shadowrocket_v2.conf"
            ),
            LocalFileLinkRouter.route(confUri, "claude_shadowrocket_v2.conf")
        )

        val confWithFragment = "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf#L1-L25"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = confWithFragment,
                fileName = "claude_shadowrocket_v2.conf",
                displayTitle = "下载配置"
            ),
            LocalFileLinkRouter.route(confWithFragment, "下载配置")
        )

        val tildeConf = "file://~/Downloads/claude_shadowrocket_v2.conf"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = tildeConf,
                fileName = "claude_shadowrocket_v2.conf",
                displayTitle = "claude_shadowrocket_v2.conf"
            ),
            LocalFileLinkRouter.route(tildeConf)
        )

        val rawWrappedConf = "https://gw.example.com/api/v1/files/raw?uri=file%3A%2F%2F%2FUsers%2Frewarding%2FDownloads%2Fclaude_shadowrocket_v2.conf&cascade_id=abc"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = rawWrappedConf,
                fileName = "claude_shadowrocket_v2.conf",
                displayTitle = "claude_shadowrocket_v2.conf"
            ),
            LocalFileLinkRouter.route(rawWrappedConf)
        )

        val relativeRawConf = "/api/v1/files/raw?uri=%2FUsers%2Frewarding%2FDownloads%2Fclaude_shadowrocket_v2.conf"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = relativeRawConf,
                fileName = "claude_shadowrocket_v2.conf",
                displayTitle = "claude_shadowrocket_v2.conf"
            ),
            LocalFileLinkRouter.route(relativeRawConf)
        )

        val configExts = listOf(
            "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
            "properties", "plist", "pac", "list", "rules", "sgmodule",
            "stoverride", "snippet", "tsv", "jsonl", "srt", "vtt", "ics", "vcf"
        )
        for (ext in configExts) {
            val u = "file:///Users/alice/Downloads/sample.$ext"
            assertTrue("Expected .$ext to be previewable", FileIconResolver.isPreviewableDocument(u))
            assertTrue("Expected .$ext to be accessible", FileIconResolver.isAccessibleDocument(u))
            assertEquals(
                "Expected .$ext to route to DownloadAndPreview",
                LocalFileLinkRoute.DownloadAndPreview(u, "sample.$ext", "sample.$ext"),
                LocalFileLinkRouter.route(u)
            )
        }
    }

    @Test
    fun fallbackDownloadsOtherSafeNonScriptLocalFiles() {
        val safeFallbacks = listOf(
            "file:///Users/alice/Downloads/backup.tar.gz" to "backup.tar.gz",
            "file:///Users/alice/Downloads/archive.7z" to "archive.7z",
            "file:///Users/alice/Downloads/profile.spx" to "profile.spx",
            "file:///Users/alice/Downloads/ruleset.mrs" to "ruleset.mrs",
            "file:///Users/alice/Downloads/firmware.bin" to "firmware.bin",
            "file:///Users/alice/Downloads/my%20book.epub" to "my book.epub",
            "file:///C:/Users/Alice/Downloads/custom.xyz" to "custom.xyz",
            "file:///Users/alice/Downloads/pinduoduo_8.6.0.apk" to "pinduoduo_8.6.0.apk",
            "file:///Users/alice/Downloads/setup.dmg" to "setup.dmg",
            "file:///Users/alice/Downloads/installer.pkg" to "installer.pkg",
            "file:///Users/alice/Downloads/tool.exe" to "tool.exe",
            "file:///Users/alice/Downloads/setup.msi" to "setup.msi",
            "file:///Users/alice/Downloads/server.jar" to "server.jar",
            "file:///Users/alice/Downloads/webapp.war" to "webapp.war",
            "file:///Users/alice/Downloads/app.ipa" to "app.ipa",
            "file:///Users/alice/Downloads/ubuntu.iso" to "ubuntu.iso",
            "file:///Users/alice/Downloads/sd_card.img" to "sd_card.img"
        )
        for ((uri, expectedName) in safeFallbacks) {
            assertEquals(
                "Safe fallback file should download: $uri",
                LocalFileLinkRoute.DownloadAndPreview(uri, expectedName, expectedName),
                LocalFileLinkRouter.route(uri)
            )
        }

        // Keynote decks (.key without credential keywords) remain allowed
        val keynote = "file:///Users/alice/Documents/Q4_Review.key"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(keynote, "Q4_Review.key", "Q4_Review.key"),
            LocalFileLinkRouter.route(keynote)
        )
    }

    @Test
    fun preservesMarkdownWeChatAndStaticArtifactRouting() {
        val staticHtml = "https://gw.example.com/static/artifacts/cid1/report.html"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(staticHtml, "report.html", "report.html"),
            LocalFileLinkRouter.route(staticHtml)
        )

        val plan = "file:///Users/alice/.gemini/antigravity/brain/id1/implementation_plan.md"
        assertEquals(
            LocalFileLinkRoute.MarkdownViewer(plan, "Implementation Plan"),
            LocalFileLinkRouter.route(plan, "implementation_plan.md")
        )

        val wxZip = "file:///Users/alice/Downloads/0123456789abcdef-%E8%81%8A%E5%A4%A9%E8%AE%B0%E5%BD%95_20261118_003107.zip"
        assertEquals(
            LocalFileLinkRoute.WeChatArchive(wxZip, "0123456789abcdef-聊天记录_20261118_003107.zip"),
            LocalFileLinkRouter.route(wxZip)
        )

        // .conf inside /brain/ should download & preview rather than Markdown viewer
        val brainConf = "file:///Users/alice/.gemini/antigravity/brain/id1/rules.conf"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(brainConf, "rules.conf", "rules.conf"),
            LocalFileLinkRouter.route(brainConf)
        )
    }

    @Test
    fun blocksSensitivePathsTraversalDangerousSchemesAndScripts() {
        val blocked = listOf(
            // Sensitive OS / credential dirs & secret files
            "file:///etc/passwd",
            "file:///etc/nginx/nginx.conf",
            "file:///private/etc/hosts",
            "file:///proc/self/environ",
            "file:///Users/alice/.ssh/id_rsa",
            "file:///Users/alice/.ssh/config",
            "file:///Users/alice/.aws/credentials",
            "file:///Users/alice/.env",
            "file:///Users/alice/.env.local",
            "file:///Users/alice/project/.env.production",
            "file:///Users/alice/project/secrets.yaml",
            "file:///Users/alice/project/credentials.toml",
            "file:///Users/alice/.gemini/settings.json",
            "file:///Users/alice/.gemini/antigravity/mcp_config.json",
            "file:///Users/alice/.gemini/antigravity/daemon/session.json",
            "file:///Users/alice/.multigravity/gateway.conf",
            "file:///Users/alice/.claude/settings.json",
            "file:///Users/alice/certs/server.key",
            "file:///Users/alice/certs/private.key",
            "file:///Users/alice/certs/fullchain.pem",
            "file:///Users/alice/secrets/release.jks",
            "file:///Users/alice/secrets/cert.p12",
            "file:///Users/alice/Downloads/../../etc/passwd",
            "file:///Users/alice/Downloads/%2e%2e/%2e%2e/etc/hosts",
            "https://gw.example.com/api/v1/files/raw?uri=file%3A%2F%2F%2FUsers%2Falice%2F%252e%252e%2F.ssh%2Fid_rsa",
            "https://gw.example.com/api/v1/files/raw?uri=%2Fetc%2Fpasswd",
            "file:///C:/Windows/System32/drivers/etc/hosts",
            "file:///C:/Users/Alice/Downloads/config.conf:hiddenstream",
            "file://~/.ssh/config",
            "file://~/.env",
            // Dangerous schemes & remote file hosts
            "javascript:alert(1)",
            "data:text/plain;base64,SGVsbG8=",
            "intent://scan/#Intent;scheme=zxing;end",
            "content://com.android.providers.downloads/documents/1",
            "tel:10086",
            "smb://10.0.0.5/share/claude_shadowrocket_v2.conf",
            "file://evil.example.com/share/claude_shadowrocket_v2.conf",
            "https://example.com/claude_shadowrocket_v2.conf",
            // Scripts & OS executables
            "file:///Users/alice/Downloads/deploy.sh",
            "file:///Users/alice/Downloads/script.py",
            "file:///Users/alice/Downloads/main.go",
            "file:///Users/alice/Downloads/app.ts",
            "file:///Users/alice/Downloads/install.command",
            "file:///Users/alice/Downloads/evil.dll",
            "file:///Users/alice/Downloads/evil.lnk",
            "file:///Users/alice/Downloads/evil.scr",
            "file:///Users/alice/Downloads/MyApp.app",
            "file:///Users/alice/Downloads/run.bat",
            "file:///Users/alice/Downloads/macro.vbs",
            "file:///Users/alice/Downloads/helper.ps1",
            "https://gw.example.com/api/v1/files/raw?uri=%2FUsers%2Falice%2FDownloads%2Fdeploy.sh",
            // Directories / extensionless non-artifact paths
            "file:///Users/alice/Downloads/",
            "file:///Users/alice/Downloads",
            "file:///Users/alice/Projects/antigravity-mobile"
        )
        for (uri in blocked) {
            assertEquals(
                "Expected BlockedOrIgnored for: $uri",
                LocalFileLinkRoute.BlockedOrIgnored,
                LocalFileLinkRouter.route(uri)
            )
        }

        // Verify FileIconResolver unwraps gateway /api/v1/files/raw?uri=... for script/executable safety
        assertTrue(FileIconResolver.isScriptFile("/api/v1/files/raw?uri=%2FUsers%2Falice%2Fdeploy.sh"))
        assertTrue(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/evil.dll"))
        assertTrue(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/evil.lnk"))
        assertFalse(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/pinduoduo_8.6.0.apk"))
        assertFalse(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/setup.dmg"))
        assertFalse(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/tool.exe"))
        assertFalse(FileIconResolver.isBlockedExecutableFile("file:///Users/alice/Downloads/claude_shadowrocket_v2.conf"))
    }

    @Test
    fun preservesLiteralHashInDirectoriesAndFilenamesIncludingBrainDwgAndWindowsDrive() {
        val brainHashDwg = "file:///Users/alice/.gemini/antigravity/brain/id1/结构CAD/1#厂房/祁东经典科技1#厂房-基础及地梁部分结构图.dwg"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = brainHashDwg,
                fileName = "祁东经典科技1#厂房-基础及地梁部分结构图.dwg",
                displayTitle = "祁东经典科技1#厂房-基础及地梁部分结构图.dwg"
            ),
            LocalFileLinkRouter.route(brainHashDwg, "祁东经典科技1#厂房-基础及地梁部分结构图.dwg")
        )

        val encodedHashDwg = "file:///Users/alice/结构CAD/1%23厂房/祁东经典科技1%23厂房-钢结构图.dwg"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = encodedHashDwg,
                fileName = "祁东经典科技1#厂房-钢结构图.dwg",
                displayTitle = "祁东经典科技1#厂房-钢结构图.dwg"
            ),
            LocalFileLinkRouter.route(encodedHashDwg)
        )

        val windowsTwoSlashDwg = "file://D:/结构CAD/1#厂房/祁东经典科技1#厂房-结构图.dwg"
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(
                uri = windowsTwoSlashDwg,
                fileName = "祁东经典科技1#厂房-结构图.dwg",
                displayTitle = "祁东经典科技1#厂房-结构图.dwg"
            ),
            LocalFileLinkRouter.route(windowsTwoSlashDwg)
        )

        val hashMdWithLineRange = "file:///Users/alice/1#厂房/Report #1.md#L10-L20"
        assertEquals(
            "file:///Users/alice/1#厂房/Report #1.md",
            LocalFileLinkRouter.stripTrailingLocalLocationSuffix(hashMdWithLineRange)
        )
        assertEquals(
            LocalFileLinkRoute.MarkdownViewer(hashMdWithLineRange, "Report #1.md"),
            LocalFileLinkRouter.route(hashMdWithLineRange, "Report #1.md")
        )

        val dottedVersionHashPdf = "file:///Users/alice/docs/v1.0#draft.pdf"
        assertEquals(
            dottedVersionHashPdf,
            LocalFileLinkRouter.stripTrailingLocalLocationSuffix(dottedVersionHashPdf)
        )
        assertEquals(
            LocalFileLinkRoute.DownloadAndPreview(dottedVersionHashPdf, "v1.0#draft.pdf", "v1.0#draft.pdf"),
            LocalFileLinkRouter.route(dottedVersionHashPdf)
        )

        // Defense-in-depth: decoy suffixes after '#' must never bypass secret or script blocklists.
        assertEquals(
            LocalFileLinkRoute.BlockedOrIgnored,
            LocalFileLinkRouter.route("file:///Users/alice/Downloads/deploy.sh#decoy.dwg")
        )
        assertEquals(
            LocalFileLinkRoute.BlockedOrIgnored,
            LocalFileLinkRouter.route("file:///Users/alice/Downloads/.env#note.txt")
        )
    }
}
