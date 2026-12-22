// Run with:
// swiftc ios/Multigravity/Services/LocalFileLinkRouter.swift ios/Tests/LocalFileLinkRouterTests.swift -o /tmp/local-file-link-router-tests && /tmp/local-file-link-router-tests && rm -f /tmp/local-file-link-router-tests

import Foundation

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private func assertFalse(_ cond: Bool, _ message: String, line: UInt = #line) {
    if cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

@main
enum LocalFileLinkRouterTests {
    static func main() {
        testShadowrocketConfAndConfigExtensions()
        testFallbackSafeNonScriptFileLinks()
        testExistingDocumentMediaMarkdownAndWeChatRoutes()
        testSensitivePathsAndTraversalBlocked()
        testDangerousSchemesAndRemoteHostsBlocked()
        testScriptsExecutablesAndDirectoriesBlocked()
        testPlainTextConfigAndExportFilenameHelpers()
        testLiteralHashDirectoriesFilenamesAndWindowsTwoSlash()
        print("LocalFileLinkRouterTests passed")
    }

    static func testShadowrocketConfAndConfigExtensions() {
        let confURL = URL(string: "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf")!
        assertEqual(
            LocalFileLinkRouter.route(url: confURL),
            .downloadAndPreview(
                uri: "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf",
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "direct file:// .conf link should route to downloadAndPreview"
        )

        let confWithFragment = URL(string: "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf#L1-L25")!
        assertEqual(
            LocalFileLinkRouter.route(url: confWithFragment),
            .downloadAndPreview(
                uri: "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf",
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "file:// .conf link with #L1-L25 fragment should strip fragment and route cleanly"
        )

        let tildeConf = URL(string: "file://~/Downloads/claude_shadowrocket_v2.conf")!
        assertEqual(
            LocalFileLinkRouter.route(url: tildeConf),
            .downloadAndPreview(
                uri: "file://~/Downloads/claude_shadowrocket_v2.conf",
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "file://~/ .conf link should route to downloadAndPreview"
        )

        let localhostConf = URL(string: "file://localhost/Users/rewarding/Downloads/claude_shadowrocket_v2.conf")!
        assertEqual(
            LocalFileLinkRouter.route(url: localhostConf),
            .downloadAndPreview(
                uri: "file://localhost/Users/rewarding/Downloads/claude_shadowrocket_v2.conf",
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "file://localhost/ .conf link should route to downloadAndPreview"
        )

        let gatewayRawConf = URL(string: "https://gw.example.com/api/v1/files/raw?uri=file%3A%2F%2F%2FUsers%2Frewarding%2FDownloads%2Fclaude_shadowrocket_v2.conf&cascade_id=abc")!
        assertEqual(
            LocalFileLinkRouter.route(url: gatewayRawConf),
            .downloadAndPreview(
                uri: gatewayRawConf.absoluteString,
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "gateway /api/v1/files/raw wrapped .conf link should preserve query and route to downloadAndPreview"
        )

        let relativeRawConf = URL(string: "/api/v1/files/raw?uri=%2FUsers%2Frewarding%2FDownloads%2Fclaude_shadowrocket_v2.conf")!
        assertEqual(
            LocalFileLinkRouter.route(url: relativeRawConf),
            .downloadAndPreview(
                uri: relativeRawConf.absoluteString,
                fileName: "claude_shadowrocket_v2.conf",
                isHTML: false
            ),
            "relative /api/v1/files/raw wrapped .conf link should route to downloadAndPreview"
        )

        let configExtensions = [
            "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
            "properties", "plist", "pac", "list", "rules", "sgmodule",
            "stoverride", "snippet", "tsv", "jsonl", "srt", "vtt", "ics", "vcf"
        ]
        for ext in configExtensions {
            let u = URL(string: "file:///Users/alice/Downloads/sample.\(ext)")!
            assertEqual(
                LocalFileLinkRouter.route(url: u),
                .downloadAndPreview(
                    uri: "file:///Users/alice/Downloads/sample.\(ext)",
                    fileName: "sample.\(ext)",
                    isHTML: false
                ),
                "expected .\(ext) to route to downloadAndPreview"
            )
        }

        // .conf inside /brain/ should download & preview instead of opening as Markdown
        let brainConf = URL(string: "file:///Users/alice/.gemini/antigravity/brain/1234/clash_rules.conf")!
        assertEqual(
            LocalFileLinkRouter.route(url: brainConf),
            .downloadAndPreview(
                uri: "file:///Users/alice/.gemini/antigravity/brain/1234/clash_rules.conf",
                fileName: "clash_rules.conf",
                isHTML: false
            ),
            ".conf inside /brain/ should route to downloadAndPreview"
        )
    }

    static func testFallbackSafeNonScriptFileLinks() {
        let fallbackSamples = [
            ("file:///Users/alice/Downloads/backup.tar.gz", "backup.tar.gz"),
            ("file:///Users/alice/Downloads/archive.7z", "archive.7z"),
            ("file:///Users/alice/Downloads/profile.spx", "profile.spx"),
            ("file:///Users/alice/Downloads/ruleset.mrs", "ruleset.mrs"),
            ("file:///Users/alice/Downloads/firmware.bin", "firmware.bin"),
            ("file:///Users/alice/Downloads/my%20book.epub", "my book.epub"),
            ("file:///C:/Users/Alice/Downloads/custom.xyz", "custom.xyz"),
            ("file:///Users/alice/Downloads/pinduoduo_8.6.0.apk", "pinduoduo_8.6.0.apk"),
            ("file:///Users/alice/Downloads/setup.dmg", "setup.dmg"),
            ("file:///Users/alice/Downloads/installer.pkg", "installer.pkg"),
            ("file:///Users/alice/Downloads/tool.exe", "tool.exe"),
            ("file:///Users/alice/Downloads/setup.msi", "setup.msi"),
            ("file:///Users/alice/Downloads/server.jar", "server.jar"),
            ("file:///Users/alice/Downloads/webapp.war", "webapp.war"),
            ("file:///Users/alice/Downloads/app.ipa", "app.ipa"),
            ("file:///Users/alice/Downloads/ubuntu.iso", "ubuntu.iso"),
            ("file:///Users/alice/Downloads/sd_card.img", "sd_card.img")
        ]
        for (raw, expectedName) in fallbackSamples {
            let u = URL(string: raw)!
            assertEqual(
                LocalFileLinkRouter.route(url: u),
                .downloadAndPreview(uri: raw, fileName: expectedName, isHTML: false),
                "safe non-script fallback should download \(raw)"
            )
        }

        // Keynote decks (.key without credential keywords) must stay allowed
        let keynote = URL(string: "file:///Users/alice/Documents/Q4_Review.key")!
        assertEqual(
            LocalFileLinkRouter.route(url: keynote),
            .downloadAndPreview(
                uri: "file:///Users/alice/Documents/Q4_Review.key",
                fileName: "Q4_Review.key",
                isHTML: false
            ),
            "Keynote .key deck should remain allowed"
        )
    }

    static func testExistingDocumentMediaMarkdownAndWeChatRoutes() {
        let html = URL(string: "file:///Users/alice/.gemini/antigravity/brain/id1/dashboard.html")!
        assertEqual(
            LocalFileLinkRouter.route(url: html),
            .downloadAndPreview(
                uri: "file:///Users/alice/.gemini/antigravity/brain/id1/dashboard.html",
                fileName: "dashboard.html",
                isHTML: true
            ),
            "HTML artifact should route with isHTML = true"
        )

        let staticHtml = URL(string: "https://gw.example.com/static/artifacts/cid1/report.html")!
        assertEqual(
            LocalFileLinkRouter.route(url: staticHtml),
            .downloadAndPreview(
                uri: staticHtml.absoluteString,
                fileName: "report.html",
                isHTML: true
            ),
            "gateway /static/artifacts/ HTML should route with isHTML = true"
        )

        let plan = URL(string: "file:///Users/alice/.gemini/antigravity/brain/id1/implementation_plan.md")!
        assertEqual(
            LocalFileLinkRouter.route(url: plan),
            .markdownViewer(
                uri: "file:///Users/alice/.gemini/antigravity/brain/id1/implementation_plan.md",
                title: "implementation_plan.md",
                isWalkthrough: false,
                isImplementationPlan: true
            ),
            "implementation_plan.md should route to markdownViewer"
        )

        let walkthrough = URL(string: "file:///Users/alice/.gemini/antigravity/brain/id1/walkthrough.md")!
        assertEqual(
            LocalFileLinkRouter.route(url: walkthrough),
            .markdownViewer(
                uri: "file:///Users/alice/.gemini/antigravity/brain/id1/walkthrough.md",
                title: "walkthrough.md",
                isWalkthrough: true,
                isImplementationPlan: false
            ),
            "walkthrough.md should route to markdownViewer"
        )

        let regularZip = URL(string: "file:///Users/alice/Downloads/release.zip")!
        assertEqual(
            LocalFileLinkRouter.route(url: regularZip),
            .downloadAndPreview(
                uri: "file:///Users/alice/Downloads/release.zip",
                fileName: "release.zip",
                isHTML: false
            ),
            "ordinary zip should download & preview"
        )

        let wxZip = URL(string: "file:///Users/alice/Downloads/0123456789abcdef-%E8%81%8A%E5%A4%A9%E8%AE%B0%E5%BD%95_20261118_003107.zip")!
        assertEqual(
            LocalFileLinkRouter.route(url: wxZip),
            .weChatArchive(
                uri: wxZip.absoluteString,
                fileName: "0123456789abcdef-聊天记录_20261118_003107.zip"
            ),
            "WeChat archive zip should route to weChatArchive"
        )
    }

    static func testSensitivePathsAndTraversalBlocked() {
        let blockedURLs = [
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
            "file://~/.env"
        ]
        for raw in blockedURLs {
            let u = URL(string: raw)!
            assertEqual(
                LocalFileLinkRouter.route(url: u),
                .blockedOrIgnored,
                "sensitive/traversal path must be blocked: \(raw)"
            )
        }
    }

    static func testDangerousSchemesAndRemoteHostsBlocked() {
        let blockedSchemes = [
            "javascript:alert(1)",
            "data:text/plain;base64,SGVsbG8=",
            "tel:10086",
            "sms:10086",
            "shortcuts://run-shortcut?name=evil",
            "smb://10.0.0.5/share/claude_shadowrocket_v2.conf",
            "ftp://example.com/claude_shadowrocket_v2.conf",
            "file://evil.example.com/share/claude_shadowrocket_v2.conf",
            "https://example.com/claude_shadowrocket_v2.conf",
            "http://example.com/downloads/config.yaml"
        ]
        for raw in blockedSchemes {
            let u = URL(string: raw)!
            assertEqual(
                LocalFileLinkRouter.route(url: u),
                .blockedOrIgnored,
                "non-local or dangerous scheme must be blocked: \(raw)"
            )
        }
    }

    static func testScriptsExecutablesAndDirectoriesBlocked() {
        let blockedFiles = [
            "file:///Users/alice/Downloads/deploy.sh",
            "file:///Users/alice/Downloads/run.bash",
            "file:///Users/alice/Downloads/init.zsh",
            "file:///Users/alice/Downloads/script.py",
            "file:///Users/alice/Downloads/main.go",
            "file:///Users/alice/Downloads/app.ts",
            "file:///Users/alice/Downloads/index.js",
            "file:///Users/alice/Downloads/App.swift",
            "file:///Users/alice/Downloads/Main.kt",
            "file:///Users/alice/Downloads/install.command",
            "file:///Users/alice/Downloads/evil.dll",
            "file:///Users/alice/Downloads/evil.lnk",
            "file:///Users/alice/Downloads/evil.scr",
            "file:///Users/alice/Downloads/MyApp.app",
            "file:///Users/alice/Downloads/run.bat",
            "file:///Users/alice/Downloads/macro.vbs",
            "file:///Users/alice/Downloads/helper.ps1",
            "https://gw.example.com/api/v1/files/raw?uri=%2FUsers%2Falice%2FDownloads%2Fdeploy.sh",
            "file:///Users/alice/Downloads/",
            "file:///Users/alice/Downloads",
            "file:///Users/alice/Projects/antigravity-mobile"
        ]
        for raw in blockedFiles {
            let u = URL(string: raw)!
            assertEqual(
                LocalFileLinkRouter.route(url: u),
                .blockedOrIgnored,
                "script/executable/directory must be blocked: \(raw)"
            )
        }
    }

    static func testPlainTextConfigAndExportFilenameHelpers() {
        assertTrue(
            LocalFileLinkRouter.isPlainTextConfigFile(URL(fileURLWithPath: "/tmp/claude_shadowrocket_v2_a1b2c3d4.conf")),
            ".conf should use plain-text config preview"
        )
        assertTrue(
            LocalFileLinkRouter.isPlainTextConfigFile(URL(fileURLWithPath: "/tmp/rules.yaml")),
            ".yaml should use plain-text config preview"
        )
        assertTrue(
            LocalFileLinkRouter.isPlainTextConfigFile(URL(fileURLWithPath: "/tmp/client.ovpn")),
            ".ovpn should use plain-text config preview"
        )
        assertFalse(
            LocalFileLinkRouter.isPlainTextConfigFile(URL(fileURLWithPath: "/tmp/archive.7z")),
            ".7z should not use plain-text config preview"
        )

        let cachedConf = URL(fileURLWithPath: "/tmp/claude_shadowrocket_v2_a1b2c3d4.conf")
        assertEqual(
            LocalFileLinkRouter.sanitizedExportFileName(title: "claude_shadowrocket_v2.conf", sourceURL: cachedConf),
            "claude_shadowrocket_v2.conf",
            "export filename should restore original .conf name without hash suffix"
        )
        assertEqual(
            LocalFileLinkRouter.sanitizedExportFileName(title: "Shadowrocket 规则", sourceURL: cachedConf),
            "Shadowrocket 规则.conf",
            "export filename should preserve real .conf extension for descriptive titles"
        )
        assertEqual(
            LocalFileLinkRouter.sanitizedExportFileName(title: "../../evil:name?.conf", sourceURL: cachedConf),
            "evil_name_.conf",
            "export filename should sanitize path traversal and illegal chars"
        )
    }

    static func testLiteralHashDirectoriesFilenamesAndWindowsTwoSlash() {
        // Simulates exact URL produced by SwiftUI AttributedString(markdown:) for `[1#厂房-基础.dwg](file:///Users/alice/.gemini/antigravity/brain/id1/结构CAD/1#厂房/祁东经典科技1#厂房-基础.dwg)`
        let swiftParsedHashDwg = URL(string: "file:///Users/alice/.gemini/antigravity/brain/id1/%E7%BB%93%E6%9E%84CAD/1#%E5%8E%82%E6%88%BF/%E7%A5%81%E4%B8%9C%E7%BB%8F%E5%85%B8%E7%A7%91%E6%8A%801%23%E5%8E%82%E6%88%BF-%E5%9F%BA%E7%A1%80.dwg")!
        let expectedEncodedDwgURI = "file:///Users/alice/.gemini/antigravity/brain/id1/%E7%BB%93%E6%9E%84CAD/1%23%E5%8E%82%E6%88%BF/%E7%A5%81%E4%B8%9C%E7%BB%8F%E5%85%B8%E7%A7%91%E6%8A%801%23%E5%8E%82%E6%88%BF-%E5%9F%BA%E7%A1%80.dwg"
        assertEqual(
            LocalFileLinkRouter.route(url: swiftParsedHashDwg),
            .downloadAndPreview(
                uri: expectedEncodedDwgURI,
                fileName: "祁东经典科技1#厂房-基础.dwg",
                isHTML: false
            ),
            "file:// .dwg under /brain/ with literal # in directory and filename must route to downloadAndPreview with %23 preserved"
        )

        // Literal '#' in directory + trailing #L10-L20 line locator (encoded as %23 by Foundation markdown parser)
        let hashMdWithLine = URL(string: "file:///Users/alice/1#%E5%8E%82%E6%88%BF/Report%20%231.md%23L10-L20")!
        assertEqual(
            LocalFileLinkRouter.route(url: hashMdWithLine),
            .markdownViewer(
                uri: "file:///Users/alice/1%23%E5%8E%82%E6%88%BF/Report%20%231.md",
                title: "Report #1.md",
                isWalkthrough: false,
                isImplementationPlan: false
            ),
            "literal # in dir and filename plus trailing %23L10-L20 should strip only line locator"
        )

        // Two-slash Windows drive URI (file://D:/...)
        let winTwoSlash = URL(string: "file://D:/CAD/1%23shop/plan.dwg")!
        assertEqual(
            LocalFileLinkRouter.route(url: winTwoSlash),
            .downloadAndPreview(
                uri: "file://D:/CAD/1%23shop/plan.dwg",
                fileName: "plan.dwg",
                isHTML: false
            ),
            "two-slash Windows drive file://D:/ URI should route to downloadAndPreview"
        )

        // Dotted version + literal '#' in filename must not truncate at '#'
        let versionHashPdf = URL(string: "file:///Users/alice/docs/v1.0%23draft.pdf")!
        assertEqual(
            LocalFileLinkRouter.route(url: versionHashPdf),
            .downloadAndPreview(
                uri: "file:///Users/alice/docs/v1.0%23draft.pdf",
                fileName: "v1.0#draft.pdf",
                isHTML: false
            ),
            "v1.0#draft.pdf must not treat #draft.pdf as anchor"
        )

        // Security defense-in-depth: decoy suffixes after '#' must still be blocked
        let decoyScript = URL(string: "file:///Users/alice/Downloads/deploy.sh#decoy.dwg")!
        assertEqual(
            LocalFileLinkRouter.route(url: decoyScript),
            .blockedOrIgnored,
            "deploy.sh#decoy.dwg must remain blocked"
        )
        let decoyEnv = URL(string: "file:///Users/alice/Downloads/.env#note.txt")!
        assertEqual(
            LocalFileLinkRouter.route(url: decoyEnv),
            .blockedOrIgnored,
            ".env#note.txt must remain blocked"
        )
    }
}
