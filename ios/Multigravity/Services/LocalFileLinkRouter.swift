import Foundation

public enum LocalFileLinkRoute: Equatable, Sendable {
    case weChatArchive(uri: String, fileName: String)
    case downloadAndPreview(uri: String, fileName: String, isHTML: Bool)
    case markdownViewer(uri: String, title: String, isWalkthrough: Bool, isImplementationPlan: Bool)
    case blockedOrIgnored
}

/// Pure-Foundation router and security boundary for local `file://` and gateway file links
/// (`/api/v1/files/raw`, `/static/artifacts/`).
///
/// Design goals:
/// 1. Support common plain-text/config profiles (`.conf`, `.cfg`, `.ini`, `.yaml`, `.yml`, `.toml`,
///    `.xml`, `.ovpn`, etc.) alongside office/media/markdown artifacts.
/// 2. Provide a safe fallback download branch for other non-script, non-executable, non-sensitive
///    `file://` and gateway raw files so users can save to Files or share/open in apps like Shadowrocket.
/// 3. Maintain strict client-side defense-in-depth mirroring gateway `files_security.go`:
///    reject dangerous schemes, remote file hosts, traversal, sensitive credential dirs/files,
///    system dirs, and script/executable auto-downloads.
public enum LocalFileLinkRouter {
    // MARK: - Extension Catalogs

    /// Plain-text configuration, profile, and structured text formats rendered directly in the
    /// native monospace viewer (with Save to Files + System Share/Open-in-App actions).
    public static let plainTextConfigExtensions: Set<String> = [
        "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
        "properties", "plist", "pac", "list", "rules",
        "sgmodule", "stoverride", "snippet",
        "tsv", "jsonl", "ndjson", "jsonc", "json5",
        "srt", "vtt", "ass", "sub",
        "ics", "vcf", "gpx", "kml"
    ]

    /// Additional safe extensions eligible for bare local path auto-linking in prose.
    public static let bareLocalPathExtraExtensions: Set<String> = [
        // Configs, profiles, subtitles, calendar & structured text
        "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
        "properties", "pac", "list", "rules", "sgmodule", "stoverride", "snippet",
        "tsv", "jsonl", "srt", "vtt", "ics", "vcf", "rtf", "epub",
        // Installers, packages, disk images & extensions
        "apk", "xapk", "apks", "apkm", "aab", "ipa",
        "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
        "iso", "img", "jar", "war", "crx", "xpi", "vsix",
        // Archives (zip is already in base bareLocalPathSafeExtensions)
        "7z", "rar", "tar", "gz", "tgz", "bz2", "xz", "zst", "lz4", "cab",
        // CAD & Design sources
        "dwg", "dxf", "psd", "ai", "eps", "sketch", "fig", "xd", "indd",
        // 3D models
        "stl", "step", "stp", "iges", "igs", "fbx", "glb", "gltf", "obj", "blend", "3mf", "usdz",
        // Office & E-books
        "odt", "ods", "odp", "mobi", "azw3", "fb2", "djvu", "cbz", "cbr", "wps", "et", "dps",
        // Fonts
        "ttf", "otf", "woff", "woff2",
        // Databases & columnar datasets
        "db", "sqlite", "sqlite3", "parquet",
        // Network rules, captures & public certificates
        "mrs", "srs", "har", "pcap", "pcapng", "cer", "crt"
    ]

    public static let documentExtensions: Set<String> = {
        var set: Set<String> = [
            "pptx", "ppt", "key", "pdf", "docx", "doc", "xlsx", "xls",
            "numbers", "pages", "ipynb", "html", "htm", "txt", "csv", "json", "log", "r",
            "rtf", "odt", "ods", "odp", "epub", "mrs", "srs"
        ]
        set.formUnion(plainTextConfigExtensions)
        return set
    }()

    public static let imageExtensions: Set<String> = [
        "png", "jpg", "jpeg", "webp", "gif", "heic", "heif", "bmp", "svg", "ico", "tiff", "tif"
    ]

    public static let videoExtensions: Set<String> = [
        "mp4", "mov", "m4v", "webm", "avi", "mkv", "3gp", "flv"
    ]

    public static let audioExtensions: Set<String> = [
        "m4a", "mp3", "wav", "aac", "caf", "flac", "ogg", "oga", "opus", "amr", "wma"
    ]

    public static let markdownExtensions: Set<String> = [
        "md", "markdown", "rmd", "rmarkdown", "tex", "latex"
    ]

    /// Script, source code, and OS executable/installer extensions that must never be
    /// downloaded or executed from chat links.
    public static let blockedScriptAndExecutableExtensions: Set<String> = [
        // Source code / programming scripts (aligned with Android FileIconResolver.scriptExtensions,
        // keeping `.r` allowed in `documentExtensions` for iOS R-script preview parity)
        "go", "py", "pyw", "js", "mjs", "cjs", "ts", "mts", "cts", "jsx", "tsx",
        "kt", "kts", "swift", "java", "c", "h", "cpp", "cc", "cxx", "hpp", "hxx",
        "cs", "rs", "rb", "php", "dart", "vue", "svelte", "lua", "scala", "clj",
        "hs", "ex", "exs", "erl", "hrl", "zig", "nim", "sol", "proto", "sql",
        "gradle", "diff", "patch",
        // Shell & automation scripts
        "sh", "bash", "zsh", "fish", "csh", "tcsh", "ksh", "command",
        "bat", "cmd", "ps1", "psm1", "psd1", "vbs", "vbe", "wsf", "wsh", "hta",
        "awk", "sed", "pl", "pm", "scpt", "applescript",
        // High-risk Windows carriers, dynamic libraries, and macOS directory bundles (.app)
        "msp", "dll", "so", "dylib", "com", "scr", "pif", "lnk", "reg", "app"
    ]

    // MARK: - Security Blocklists (Mirrored from Go internal/proxy/files_security.go)

    private static let sensitiveDirSubstrings: [String] = [
        "/.ssh/", "/.gnupg/", "/.aws/", "/.docker/", "/library/keychains/",
        "/library/application support/",
        "/library/cookies/", "/library/safari/", "/library/mail/",
        "/library/messages/", "/library/containers/", "/library/group containers/",
        "/.kube/", "/.config/gcloud/", "/gcloud/",
        "/.multigravity/", "/.antigravity-mobile/",
        "/.antigravity_cockpit/", "/.cockpit-tools/", "/.hal9000/",
        "/.claude/", "/.codex/", "/.cursor/",
        "/.acme.sh/", "/.lego/", "/.certbot/",
        "/.config/gh/", "/.config/hub/", "/.config/rclone/", "/.config/op/", "/.config/doctl/",
        "/.config/google-chrome/", "/.config/chromium/", "/.config/bravesoftware/", "/.mozilla/",
        "/.azure/", "/.oci/", "/.terraform.d/", "/.password-store/", "/.local/share/keyrings/",
        "/.cargo/", "/.gem/", "/.m2/", "/.gradle/", "/.config/pip/",
        "/.gemini/antigravity/daemon/", "/.gemini/antigravity/presence/",
        "/.gemini/antigravity-cli/daemon/", "/.gemini/antigravity-cli/presence/"
    ]

    private static let blockedSystemDirPrefixes: [String] = [
        "/etc", "/private/etc", "/proc", "/sys", "/dev", "/system", "/sbin", "/usr/sbin"
    ]

    private static let blockedWindowsSystemPrefixes: [String] = [
        "/windows", "/programdata", "/program files", "/program files (x86)",
        "/$recycle.bin", "/system volume information", "/recovery", "/config.msi",
        "/msocache", "/perflogs", "/$winreagent", "/boot", "/efi",
        "/pagefile.sys", "/hiberfil.sys", "/swapfile.sys"
    ]

    private static let blockedGeminiConfigSuffixes: [String] = [
        "/.gemini/settings.json",
        "/.gemini/config/config.json",
        "/.gemini/antigravity/settings.json",
        "/.gemini/antigravity/mcp_config.json",
        "/.gemini/antigravity/antigravity_state.pbtxt",
        "/.gemini/antigravity/agyhub_summaries_proto.pb",
        "/.gemini/antigravity-cli/settings.json",
        "/.gemini/antigravity-cli/mcp_config.json",
        "/.gemini/antigravity-cli/antigravity_state.pbtxt",
        "/.gemini/antigravity-cli/agyhub_summaries_proto.pb"
    ]

    private static let sensitiveExactBaseNames: Set<String> = [
        "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa",
        ".env", ".envrc", ".git-credentials", ".gitconfig", ".netrc", ".dockercfg", ".npmrc", ".pypirc",
        ".bash_history", ".zsh_history", ".python_history", ".node_repl_history", ".psql_history", ".mysql_history",
        ".zshrc", ".zprofile", ".zshenv", ".bashrc", ".bash_profile", ".profile",
        ".pgpass", ".my.cnf", ".vault-token", ".s3cfg", ".boto", "credentials", "credentials.toml",
        "hosts.yml", "secrets.json", "secrets.yml", "secrets.yaml", "service-account.json",
        "oauth_creds.json", "jetski-standalone-oauth-token", "antigravity-oauth-token",
        "google_accounts.json", "mcp_config.json",
        "auth_store.json", "e2ee_identity.json", "credentials.db", "credentials.json",
        "secure-account-storage.key", "cf_tunnel.json", "admin_token",
        "server.key", "client.key", "ca.key", "tls.key", "ssl.key", "privkey.key",
        "privkey.pem", "domain.key", "host.key", "cert.key", "root.key"
    ]

    private static let blockedSecretExtensions: Set<String> = [
        "pem", "p12", "pfx", "jks", "keystore", "kdbx", "ppk"
    ]

    private static let sensitiveKeyKeywords: [String] = [
        "id_", "private", "secret", "tls", "ssl", "server", "client",
        "cert", "ca", "rsa", "ecdsa", "ed25519", "dsa", "priv", "domain", "host",
        "storage", "account", "master", "encrypt", "auth", "token", "cred", "api"
    ]

    private static let lineSuffixRegex = try? NSRegularExpression(
        pattern: #":(?:L?\d+(?:-[a-zA-Z]?\d+)?|\d+(?::\d+)?)$"#
    )

    private static let lineFragmentRegex = try? NSRegularExpression(
        pattern: #"^L?\d+(?:[:-]L?\d+)?$"#,
        options: [.caseInsensitive]
    )

    private static func hasRealFileExtension(_ segment: String) -> Bool {
        guard let dotIdx = segment.lastIndex(of: "."), dotIdx > segment.startIndex else {
            return false
        }
        let nextIdx = segment.index(after: dotIdx)
        guard nextIdx < segment.endIndex else { return false }
        let ext = String(segment[nextIdx...])
        guard ext.count <= 16 else { return false }
        var hasLetter = false
        for scalar in ext.unicodeScalars {
            let v = scalar.value
            if (v >= 65 && v <= 90) || (v >= 97 && v <= 122) {
                hasLetter = true
            } else if !(v >= 48 && v <= 57) {
                return false
            }
        }
        return hasLetter
    }

    private static func matchesLineFragment(_ frag: String) -> Bool {
        guard !frag.isEmpty, let regex = lineFragmentRegex else { return false }
        let ns = frag as NSString
        return regex.firstMatch(in: frag, range: NSRange(location: 0, length: ns.length)) != nil
    }

    /// Strips genuine trailing URI location fragments (`#L10-L20`, `#section` after `.ext`) and
    /// trailing query strings (`?v=1`) inside the final path segment, while preserving literal `#`
    /// characters that belong to directory or file names (e.g. `1#厂房/祁东经典科技1#厂房-基础.dwg`).
    ///
    /// Do NOT pass full gateway `/api/v1/files/raw?uri=...` URLs here; unwrap `uri=` first.
    public static func stripTrailingLocalLocationSuffix(_ raw: String) -> String {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty else { return s }

        for _ in 0..<2 {
            let lastFwd = s.lastIndex(of: "/")
            let lastBack = s.lastIndex(of: "\\")
            let lastSlash: String.Index? = {
                switch (lastFwd, lastBack) {
                case let (a?, b?): return a > b ? a : b
                case let (a?, nil): return a
                case let (nil, b?): return b
                case (nil, nil): return nil
                }
            }()
            let segStart = lastSlash.map { s.index(after: $0) } ?? s.startIndex

            let lastHash = s.lastIndex(of: "#")
            let lastEncodedRange = s.range(of: "%23", options: [.backwards, .caseInsensitive])
            let markerRange: Range<String.Index>?
            if let h = lastHash, h >= segStart, (lastEncodedRange == nil || h >= lastEncodedRange!.lowerBound) {
                markerRange = h..<s.index(after: h)
            } else if let enc = lastEncodedRange, enc.lowerBound >= segStart {
                markerRange = enc
            } else {
                markerRange = nil
            }
            guard let mRange = markerRange else { break }

            let segBefore = String(s[segStart..<mRange.lowerBound])
            let segBeforeNoQuery = segBefore.split(separator: "?", maxSplits: 1, omittingEmptySubsequences: false)
                .first.map(String.init) ?? segBefore
            let frag = String(s[mRange.upperBound...])
            let isExplicitLineAnchor = !segBeforeNoQuery.isEmpty && matchesLineFragment(frag)
            let isPostExtensionAnchor = hasRealFileExtension(segBeforeNoQuery) && !hasRealFileExtension(frag)
            if isExplicitLineAnchor || isPostExtensionAnchor {
                s = String(s[..<mRange.lowerBound])
            } else {
                break
            }
        }

        let lastFwd = s.lastIndex(of: "/")
        let lastBack = s.lastIndex(of: "\\")
        let lastSlash: String.Index? = {
            switch (lastFwd, lastBack) {
            case let (a?, b?): return a > b ? a : b
            case let (a?, nil): return a
            case let (nil, b?): return b
            case (nil, nil): return nil
            }
        }()
        let segStart = lastSlash.map { s.index(after: $0) } ?? s.startIndex
        if let qIdx = s[segStart...].firstIndex(of: "?") {
            s = String(s[..<qIdx])
        }
        return s
    }

    private static let weChatTimestampZipRegex = try? NSRegularExpression(
        pattern: #"^聊天记录_\d{8}_\d{6}\.zip$"#,
        options: [.caseInsensitive]
    )

    // MARK: - Public Routing Entry Point

    /// Classifies a tapped URL into a safe local-file action or `.blockedOrIgnored`.
    /// External `http`/`https` web links and `sidecar://` links must be handled before calling this
    /// (this router also rejects arbitrary external web links and non-file schemes defensively).
    public static func route(url: URL, defaultTitle: String = String(localized: "文档详情")) -> LocalFileLinkRoute {
        let clean = url.absoluteString.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return .blockedOrIgnored }

        let scheme = url.scheme?.lowercased() ?? ""
        let lowerClean = clean.lowercased()
        let isGatewayRawOrArtifact: Bool = {
            if scheme == "http" || scheme == "https" {
                let lowerPath = url.path.lowercased()
                return lowerPath.hasSuffix("/api/v1/files/raw")
                    || lowerPath.contains("/static/artifacts/")
                    || lowerClean.contains("/api/v1/files/raw")
                    || lowerClean.contains("/static/artifacts/")
            }
            if scheme.isEmpty {
                return lowerClean.hasPrefix("/api/v1/files/raw")
                    || lowerClean.hasPrefix("/static/artifacts/")
            }
            return false
        }()

        let isLocalFileScheme = (scheme == "file")
        guard isLocalFileScheme || isGatewayRawOrArtifact else {
            return .blockedOrIgnored
        }

        if isLocalFileScheme {
            let host = (url.host ?? "").lowercased()
            let afterScheme = stripFileSchemePrefix(clean)
            let afterChars = Array(afterScheme)
            let isTwoSlashWindowsDrive = afterChars.count >= 3
                && afterChars[0].isASCII && afterChars[0].isLetter
                && afterChars[1] == ":"
                && (afterChars[2] == "/" || afterChars[2] == "\\")
            // Reject remote SMB/UNC file hosts such as file://evil.com/share/a.conf
            guard host.isEmpty || host == "localhost" || host == "~" || isTwoSlashWindowsDrive else {
                return .blockedOrIgnored
            }
        }

        let comps = URLComponents(url: url, resolvingAgainstBaseURL: false)
        let uriParam = comps?.queryItems?.first(where: { $0.name == "uri" })?.value?
            .trimmingCharacters(in: .whitespacesAndNewlines)

        // Strip genuine trailing location fragments/queries on file:// URIs while preserving literal '#'
        // in directory or file names (e.g. `1#厂房/1#图.dwg`). Re-encode literal '#' as `%23` so downstream
        // URL/URLComponents consumers never misclassify path characters as a fragment.
        // For gateway HTTP(S) or relative raw URLs, keep the intact URL string so query params stay valid.
        let fileTargetURI: String = {
            if isLocalFileScheme {
                let stripped = stripTrailingLocalLocationSuffix(clean)
                if !stripped.isEmpty {
                    return stripped.replacingOccurrences(of: "#", with: "%23")
                }
            }
            return clean
        }()

        // Resolve the effective filesystem path for security checks & extension extraction.
        let effectivePath: String = {
            if let param = uriParam, !param.isEmpty {
                return stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(param))
            }
            if isLocalFileScheme {
                let rawAfterScheme = stripFileSchemePrefix(stripTrailingLocalLocationSuffix(clean))
                return stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(rawAfterScheme))
            }
            return stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(url.path))
        }()

        let decodedFileName: String = {
            if let param = uriParam, !param.isEmpty {
                let stripped = stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(param))
                let fn = lastPathSegment(of: stripped)
                if !fn.isEmpty && fn.lowercased() != "raw" && fn != "." && fn != ".." {
                    return fn
                }
            }
            let pathSeg = lastPathSegment(of: effectivePath)
            if !pathSeg.isEmpty && pathSeg.lowercased() != "raw" && pathSeg != "." && pathSeg != ".." {
                return pathSeg
            }
            let last = url.lastPathComponent.removingPercentEncoding ?? url.lastPathComponent
            if !last.isEmpty && last.lowercased() != "raw" && last != "/" && last != "." && last != ".." {
                return last
            }
            return defaultTitle
        }()

        // Security gate: ALWAYS block sensitive paths, traversal, credential files, and OS dirs first.
        let rawToInspect = (uriParam?.isEmpty == false ? uriParam! : clean)
        if isSensitiveOrUnsafePath(rawURI: rawToInspect, effectivePath: effectivePath, decodedFileName: decodedFileName) {
            return .blockedOrIgnored
        }

        let ext = extractSafeExtension(from: effectivePath)
            .ifEmpty { extractSafeExtension(from: decodedFileName) }

        // Block scripts & OS executables before any preview/fallback branch (also inspect pre-# prefix
        // so decoy suffixes like `deploy.sh#decoy.dwg` can never bypass the blocklist).
        let preHashPathExt: String = {
            if let hashIdx = effectivePath.firstIndex(of: "#") {
                return extractSafeExtension(from: String(effectivePath[..<hashIdx]))
            }
            return ""
        }()
        if (!ext.isEmpty && blockedScriptAndExecutableExtensions.contains(ext))
            || (!preHashPathExt.isEmpty && blockedScriptAndExecutableExtensions.contains(preHashPathExt)) {
            return .blockedOrIgnored
        }

        // 1. ZIP & WeChat chat archives
        if ext == "zip" {
            if isWeChatChatArchive(decodedFileName) || isWeChatChatArchive(effectivePath) {
                return .weChatArchive(uri: fileTargetURI, fileName: decodedFileName)
            }
            return .downloadAndPreview(uri: fileTargetURI, fileName: decodedFileName, isHTML: false)
        }

        // 2. Explicit previewable documents, configs, images, video & audio
        if !ext.isEmpty && (
            documentExtensions.contains(ext)
                || imageExtensions.contains(ext)
                || videoExtensions.contains(ext)
                || audioExtensions.contains(ext)
        ) {
            let isHTML = (ext == "html" || ext == "htm")
            return .downloadAndPreview(uri: fileTargetURI, fileName: decodedFileName, isHTML: isHTML)
        }

        // 3. Markdown, LaTeX & Plan/Brain Artifacts
        let pathLower = effectivePath.lowercased()
        let targetLower = decodeUpToTwoPasses(fileTargetURI).lowercased()
        let isWalkthrough = targetLower.contains("walkthrough") || pathLower.contains("walkthrough")
        let isImplementationPlan = targetLower.contains("implementation_plan") || pathLower.contains("implementation_plan")
        let isMarkdownOrArtifact = markdownExtensions.contains(ext)
            || isImplementationPlan
            || isWalkthrough
            || pathLower.contains("/brain/")
            || pathLower.contains("/static/artifacts/")
            || targetLower.contains("/brain/")
            || targetLower.contains("/static/artifacts/")

        if isMarkdownOrArtifact && (ext.isEmpty || markdownExtensions.contains(ext)) {
            return .markdownViewer(
                uri: fileTargetURI,
                title: decodedFileName,
                isWalkthrough: isWalkthrough,
                isImplementationPlan: isImplementationPlan
            )
        }

        // 4. Safe fallback download branch for other non-script, non-directory local files
        // (e.g. .tar.gz, .7z, .rar, .bin, .custom, .spx, etc.)
        let trimmedRawPath: String = {
            if let param = uriParam, !param.isEmpty {
                return stripQueryAndFragmentOnly(decodeUpToTwoPasses(param))
            }
            return stripQueryAndFragmentOnly(decodeUpToTwoPasses(url.absoluteString))
        }()
        let isDirectoryPath = trimmedRawPath.hasSuffix("/") || trimmedRawPath.hasSuffix("\\")
        let hasValidFileName = !decodedFileName.isEmpty
            && decodedFileName != defaultTitle
            && decodedFileName != "."
            && decodedFileName != ".."
            && decodedFileName.lowercased() != "raw"

        if !isDirectoryPath && hasValidFileName && !ext.isEmpty {
            return .downloadAndPreview(uri: fileTargetURI, fileName: decodedFileName, isHTML: false)
        }

        return .blockedOrIgnored
    }

    // MARK: - Helpers for Preview & Export

    /// Reports whether the URL points to a plain-text/config file that should render in the native
    /// selectable text viewer inside `QuickLookPreviewSheet`.
    public static func isPlainTextConfigFile(_ url: URL) -> Bool {
        let ext = url.pathExtension.lowercased()
        if plainTextConfigExtensions.contains(ext) {
            return true
        }
        if let comps = URLComponents(url: url, resolvingAgainstBaseURL: false),
           let uri = comps.queryItems?.first(where: { $0.name == "uri" })?.value {
            let uriExt = extractSafeExtension(from: uri)
            if plainTextConfigExtensions.contains(uriExt) {
                return true
            }
        }
        return false
    }

    /// Produces a clean, safe single-segment filename for exporting to Files or sharing to apps
    /// like Shadowrocket, preserving the source file's real extension while removing internal cache hash suffixes.
    public static func sanitizedExportFileName(title: String, sourceURL: URL) -> String {
        let rawExt = sourceURL.pathExtension.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let safeExt: String = {
            guard !rawExt.isEmpty, rawExt.count <= 16,
                  rawExt.unicodeScalars.allSatisfy({ ($0.value >= 48 && $0.value <= 57) || ($0.value >= 97 && $0.value <= 122) }) else {
                return ""
            }
            return rawExt
        }()

        let rawTitle = (title.removingPercentEncoding ?? title)
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let candidateBase = lastPathSegment(of: rawTitle)
        var sanitized = candidateBase
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .replacingOccurrences(of: "?", with: "_")
            .replacingOccurrences(of: "*", with: "_")
            .replacingOccurrences(of: "\"", with: "_")
            .replacingOccurrences(of: "<", with: "_")
            .replacingOccurrences(of: ">", with: "_")
            .replacingOccurrences(of: "|", with: "_")
            .replacingOccurrences(of: "\0", with: "")
            .replacingOccurrences(of: "\r", with: "_")
            .replacingOccurrences(of: "\n", with: "_")
            .trimmingCharacters(in: CharacterSet(charactersIn: ". "))

        if sanitized.isEmpty || sanitized == "." || sanitized == ".." {
            let fallback = (sourceURL.lastPathComponent.removingPercentEncoding ?? sourceURL.lastPathComponent)
                .trimmingCharacters(in: CharacterSet(charactersIn: ". "))
            return fallback.isEmpty ? "document" : fallback
        }

        // Bound filename UTF-8 length safely below APFS 255-byte limit while preserving extension.
        let extSuffix = safeExt.isEmpty ? "" : ".\(safeExt)"
        if !safeExt.isEmpty && sanitized.lowercased().hasSuffix(extSuffix) {
            let stem = String(sanitized.dropLast(extSuffix.count))
            sanitized = truncateUTF8(stem, maxBytes: 120) + extSuffix
        } else if !safeExt.isEmpty {
            sanitized = truncateUTF8(sanitized, maxBytes: 120) + extSuffix
        } else {
            sanitized = truncateUTF8(sanitized, maxBytes: 120)
        }
        return sanitized
    }

    // MARK: - Security Validation

    public static func isSensitiveOrUnsafePath(
        rawURI: String,
        effectivePath: String,
        decodedFileName: String
    ) -> Bool {
        let candidates = [rawURI, decodeUpToTwoPasses(rawURI), effectivePath, decodedFileName]
        for cand in candidates {
            if cand.contains("\0") || cand.contains("\r") || cand.contains("\n") {
                return true
            }
            let lowerCand = cand.lowercased()
            if lowerCand.contains("%00") || lowerCand.contains("%0a") || lowerCand.contains("%0d") {
                return true
            }
        }

        let normalized = normalizeSlashPath(effectivePath)
        let lowerNorm = normalized.lowercased()

        // Block path traversal segments ("..") in both raw (decoded) and normalized forms.
        if hasParentTraversalSegment(decodeUpToTwoPasses(rawURI)) || hasParentTraversalSegment(normalized) {
            return true
        }

        // Block Windows device / extended prefixes (\\.\, \\?\) and UNC paths (//server/share)
        let rawNoFileScheme = stripFileSchemePrefix(decodeUpToTwoPasses(rawURI))
        if rawNoFileScheme.hasPrefix("\\\\.\\")
            || rawNoFileScheme.hasPrefix("\\\\?\\")
            || rawNoFileScheme.hasPrefix("//./")
            || rawNoFileScheme.hasPrefix("//?/")
            || rawNoFileScheme.hasPrefix("\\\\")
            || rawNoFileScheme.hasPrefix("//") {
            return true
        }

        // Block Windows NTFS Alternate Data Streams (any ':' inside a segment after optional drive prefix)
        if hasNtfsAlternateDataStream(normalized) {
            return true
        }

        // Block Unix OS system directories
        for prefix in blockedSystemDirPrefixes {
            if lowerNorm == prefix || lowerNorm.hasPrefix(prefix + "/") {
                return true
            }
        }

        // Block Windows OS system directories (C:/Windows, etc.)
        if isBlockedWindowsSystemPath(lowerNorm) {
            return true
        }

        // Block sensitive credential, browser, keychain, and agent-internal directories
        let paddedPath = lowerNorm.hasPrefix("/") ? lowerNorm : "/" + lowerNorm
        for sd in sensitiveDirSubstrings {
            let trimmedDir = sd.hasSuffix("/") ? String(sd.dropLast()) : sd
            if paddedPath.contains(sd) || paddedPath.hasSuffix(trimmedDir) {
                return true
            }
        }

        // Block specific Gemini/Antigravity internal config files
        for suffix in blockedGeminiConfigSuffixes {
            if paddedPath.hasSuffix(suffix) {
                return true
            }
        }

        // Block sensitive basenames & credential extensions (check both full name and pre-# prefix).
        let rawBaseName = lastPathSegment(of: normalized).lowercased()
        let preHashBaseName: String = {
            if let hashIdx = rawBaseName.firstIndex(of: "#") {
                return String(rawBaseName[..<hashIdx])
            }
            return rawBaseName
        }()
        let baseCandidates = [
            rawBaseName,
            rawBaseName.trimmingCharacters(in: CharacterSet(charactersIn: ". ")),
            preHashBaseName,
            preHashBaseName.trimmingCharacters(in: CharacterSet(charactersIn: ". "))
        ].filter { !$0.isEmpty }

        for candName in baseCandidates {
            if sensitiveExactBaseNames.contains(candName) {
                return true
            }
            if candName.hasPrefix(".env.") || candName.hasPrefix("id_rsa")
                || candName.hasPrefix("id_ed25519") || candName.hasPrefix("mcp_config.json") {
                return true
            }
            let ext = extractSafeExtension(from: candName)
            if blockedSecretExtensions.contains(ext) {
                return true
            }
            // .key is allowed for Keynote decks (e.g. Q4_Deck.key) but blocked for credential/TLS keys.
            if candName.hasSuffix(".key") {
                for kw in sensitiveKeyKeywords where candName.contains(kw) {
                    return true
                }
            }
        }

        return false
    }

    // MARK: - Internal String & Path Helpers

    public static func extractSafeExtension(from raw: String) -> String {
        let cleaned = stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(raw))
        let name = lastPathSegment(of: cleaned)
        guard let dotIdx = name.lastIndex(of: "."), dotIdx > name.startIndex else {
            return ""
        }
        let nextIdx = name.index(after: dotIdx)
        guard nextIdx < name.endIndex else { return "" }
        let ext = String(name[nextIdx...])
        guard ext.count <= 16,
              ext.unicodeScalars.allSatisfy({
                  ($0.value >= 48 && $0.value <= 57)
                      || ($0.value >= 65 && $0.value <= 90)
                      || ($0.value >= 97 && $0.value <= 122)
              }) else {
            return ""
        }
        return ext.lowercased()
    }

    public static func isWeChatChatArchive(_ pathOrName: String) -> Bool {
        var str = pathOrName.trimmingCharacters(in: CharacterSet(charactersIn: " \t\n\r`'\""))
        guard !str.isEmpty else { return false }
        if str.lowercased().hasPrefix("file://") { str = String(str.dropFirst(7)) }
        str = stripQueryAndFragmentOnly(str)
        let rawBase = lastPathSegment(of: str)
        let base = stripHexCollisionPrefix(rawBase)
        guard base.lowercased().hasSuffix(".zip") else { return false }
        if let regex = weChatTimestampZipRegex {
            let ns = base as NSString
            if regex.firstMatch(in: base, range: NSRange(location: 0, length: ns.length)) != nil {
                return true
            }
        }
        return base.hasPrefix("聊天记录")
    }

    private static func stripHexCollisionPrefix(_ name: String) -> String {
        guard name.count > 17 else { return name }
        let idx = name.index(name.startIndex, offsetBy: 16)
        let prefix = name[name.startIndex..<idx]
        if name[idx] == "-" && prefix.allSatisfy({ $0.isHexDigit && !$0.isUppercase }) {
            return String(name[name.index(after: idx)...])
        }
        return name
    }

    private static func decodeUpToTwoPasses(_ raw: String) -> String {
        let pass1 = raw.removingPercentEncoding ?? raw
        if pass1 == raw { return raw }
        return pass1.removingPercentEncoding ?? pass1
    }

    private static func stripQueryAndFragmentOnly(_ raw: String) -> String {
        return stripTrailingLocalLocationSuffix(raw)
    }

    private static func stripQueryFragmentAndLineSuffix(_ raw: String) -> String {
        var s = stripQueryAndFragmentOnly(raw)
        if let regex = lineSuffixRegex {
            let ns = s as NSString
            let range = NSRange(location: 0, length: ns.length)
            if let match = regex.firstMatch(in: s, range: range), match.range.location > 1 {
                s = ns.substring(to: match.range.location)
            }
        }
        return s.trimmingCharacters(in: CharacterSet(charactersIn: " \t\n\r`'\""))
    }

    private static func stripFileSchemePrefix(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.lowercased().hasPrefix("file://") {
            return String(trimmed.dropFirst(7))
        }
        return trimmed
    }

    private static func normalizeSlashPath(_ raw: String) -> String {
        var s = stripFileSchemePrefix(raw).replacingOccurrences(of: "\\", with: "/")
        if s.lowercased().hasPrefix("localhost/") {
            s = String(s.dropFirst("localhost".count))
        }
        // RFC 8089 Windows drive path "/C:/Users/..." -> "C:/Users/..."
        let chars = Array(s)
        if chars.count >= 4,
           chars[0] == "/",
           chars[1].isASCII && chars[1].isLetter,
           chars[2] == ":",
           chars[3] == "/" {
            s = String(s.dropFirst())
        }
        while s.count > 1 && s.hasSuffix("/") {
            s.removeLast()
        }
        return s
    }

    private static func lastPathSegment(of path: String) -> String {
        let normalized = path.replacingOccurrences(of: "\\", with: "/")
            .trimmingCharacters(in: CharacterSet(charactersIn: "/"))
        guard !normalized.isEmpty else { return "" }
        if let idx = normalized.lastIndex(of: "/") {
            return String(normalized[normalized.index(after: idx)...])
        }
        return normalized
    }

    private static func hasParentTraversalSegment(_ raw: String) -> Bool {
        let stripped = stripQueryAndFragmentOnly(stripFileSchemePrefix(raw))
        let segments = stripped.split(whereSeparator: { $0 == "/" || $0 == "\\" })
        return segments.contains(where: { $0 == ".." })
    }

    private static func hasNtfsAlternateDataStream(_ slashPath: String) -> Bool {
        var rest = slashPath
        let chars = Array(rest)
        if chars.count >= 2 && chars[0].isASCII && chars[0].isLetter && chars[1] == ":" {
            rest = String(rest.dropFirst(2))
        } else if chars.count >= 3 && chars[0] == "/" && chars[1].isASCII && chars[1].isLetter && chars[2] == ":" {
            rest = String(rest.dropFirst(3))
        }
        let segments = rest.split(separator: "/")
        return segments.contains(where: { $0.contains(":") })
    }

    private static func isBlockedWindowsSystemPath(_ lowerSlash: String) -> Bool {
        let chars = Array(lowerSlash)
        guard chars.count >= 3,
              chars[0].isASCII && chars[0].isLetter,
              chars[1] == ":" else {
            return false
        }
        let rest = String(lowerSlash.dropFirst(2))
        for prefix in blockedWindowsSystemPrefixes {
            if rest == prefix || rest.hasPrefix(prefix + "/") {
                return true
            }
        }
        return false
    }

    private static func truncateUTF8(_ input: String, maxBytes: Int) -> String {
        guard input.utf8.count > maxBytes else { return input }
        var out = ""
        var count = 0
        for ch in input {
            let n = String(ch).utf8.count
            if count + n > maxBytes { break }
            out.append(ch)
            count += n
        }
        return out.isEmpty ? "document" : out
    }
}

private extension String {
    func ifEmpty(_ fallback: () -> String) -> String {
        isEmpty ? fallback() : self
    }
}
