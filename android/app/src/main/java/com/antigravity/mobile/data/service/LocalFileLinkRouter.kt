package com.antigravity.mobile.data.service

import java.net.URLDecoder

sealed class LocalFileLinkRoute {
    data class WeChatArchive(val uri: String, val fileName: String) : LocalFileLinkRoute()
    data class DownloadAndPreview(val uri: String, val fileName: String, val displayTitle: String) : LocalFileLinkRoute()
    data class MarkdownViewer(val uri: String, val title: String) : LocalFileLinkRoute()
    data object BlockedOrIgnored : LocalFileLinkRoute()
}

/**
 * Pure-JVM router and security validator for local `file://`, gateway `/api/v1/files/raw`,
 * `/static/artifacts/`, and local file path links (1:1 aligned with iOS `LocalFileLinkRouter.swift`).
 *
 * - Supports expanded plain-text/config extensions (`.conf`, `.cfg`, `.ini`, `.yaml`, `.yml`,
 *   `.toml`, `.xml`, `.ovpn`, etc.).
 * - Provides a safe non-script fallback download branch for other non-directory `file://` and
 *   gateway raw links so users can preview, save to Downloads, share, or open in external apps.
 * - Enforces client-side defense-in-depth mirroring gateway `files_security.go`: blocks dangerous
 *   schemes, remote `file://host/` hosts, traversal, sensitive credential dirs/files, system dirs,
 *   and scripts/executables.
 */
object LocalFileLinkRouter {

    private val schemePrefixRegex = Regex("""^([a-zA-Z][a-zA-Z0-9+.-]*):""")
    private val windowsDrivePrefixRegex = Regex("""^[a-zA-Z]:[\\/]""")
    private val lineSuffixRegex = Regex(""":(?:L?\d+(?:-[a-zA-Z]?\d+)?|\d+(?::\d+)?)$""")
    private val lineFragmentRegex = Regex("""^L?\d+(?:[:-]L?\d+)?$""", RegexOption.IGNORE_CASE)
    private val safeFileExtRegex = Regex("""^[a-zA-Z0-9]{1,16}$""")

    private fun hasRealFileExtension(segment: String): Boolean {
        val dotIdx = segment.lastIndexOf('.')
        if (dotIdx <= 0 || dotIdx >= segment.lastIndex) return false
        val ext = segment.substring(dotIdx + 1)
        return safeFileExtRegex.matches(ext) && ext.any { (it in 'a'..'z') || (it in 'A'..'Z') }
    }

    /**
     * Strips genuine trailing URI location fragments (`#L10-L20`, `#section` after `.ext`) and
     * trailing query strings (`?v=1`) inside the final path segment, while preserving literal `#`
     * characters in directory or file names (e.g. `1#厂房/祁东经典科技1#厂房-基础.dwg`, `Report #1.md`).
     *
     * Do NOT pass full gateway `/api/v1/files/raw?uri=...` HTTP URLs here; unwrap `uri=` first.
     */
    fun stripTrailingLocalLocationSuffix(raw: String): String {
        var s = raw.trim()
        if (s.isEmpty()) return s

        // Strip trailing #fragment (or percent-encoded %23fragment) inside the final segment ONLY when
        // it is an explicit line locator (#L10-L20, #10-20) or an anchor after a real file extension.
        repeat(2) {
            val lastSlash = maxOf(s.lastIndexOf('/'), s.lastIndexOf('\\'))
            val lastHash = s.lastIndexOf('#')
            val lastEncodedHash = s.lastIndexOf("%23", ignoreCase = true)
            val markerIdx: Int
            val markerLen: Int
            if (lastHash > lastSlash && lastHash >= lastEncodedHash) {
                markerIdx = lastHash
                markerLen = 1
            } else if (lastEncodedHash > lastSlash) {
                markerIdx = lastEncodedHash
                markerLen = 3
            } else {
                return@repeat
            }
            val segBefore = s.substring(lastSlash + 1, markerIdx)
            val segBeforeNoQuery = segBefore.substringBefore('?')
            val frag = s.substring(markerIdx + markerLen)
            val isExplicitLineAnchor = segBeforeNoQuery.isNotEmpty() && lineFragmentRegex.matches(frag)
            val isPostExtensionAnchor = hasRealFileExtension(segBeforeNoQuery) && !hasRealFileExtension(frag)
            if (isExplicitLineAnchor || isPostExtensionAnchor) {
                s = s.substring(0, markerIdx)
            } else {
                return@repeat
            }
        }

        val lastSlashForQuery = maxOf(s.lastIndexOf('/'), s.lastIndexOf('\\'))
        val qIdx = s.indexOf('?', startIndex = lastSlashForQuery + 1)
        if (qIdx > lastSlashForQuery) {
            s = s.substring(0, qIdx)
        }
        return s
    }

    val plainTextConfigExtensions: Set<String> = setOf(
        "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
        "properties", "plist", "pac", "list", "rules",
        "sgmodule", "stoverride", "snippet",
        "tsv", "jsonl", "ndjson", "jsonc", "json5",
        "srt", "vtt", "ass", "sub",
        "ics", "vcf", "gpx", "kml"
    )

    val bareLocalPathExtraExtensions: Set<String> = setOf(
        // Configs, profiles, subtitles, calendar & structured text
        "conf", "cfg", "ini", "yaml", "yml", "toml", "xml", "ovpn",
        "properties", "pac", "list", "rules", "sgmodule", "stoverride", "snippet",
        "tsv", "jsonl", "srt", "vtt", "ics", "vcf", "rtf", "epub",
        // Installers, packages, disk images & extensions
        "apk", "xapk", "apks", "apkm", "aab", "ipa",
        "dmg", "pkg", "exe", "msi", "deb", "rpm", "appimage",
        "iso", "img", "jar", "war", "crx", "xpi", "vsix",
        // Archives (zip is already in base BARE_LOCAL_PATH_SAFE_EXTENSIONS)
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
    )

    private val sensitiveDirSubstrings: List<String> = listOf(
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
    )

    private val blockedSystemDirPrefixes: List<String> = listOf(
        "/etc", "/private/etc", "/proc", "/sys", "/dev", "/system", "/sbin", "/usr/sbin"
    )

    private val blockedWindowsSystemPrefixes: List<String> = listOf(
        "/windows", "/programdata", "/program files", "/program files (x86)",
        "/\$recycle.bin", "/system volume information", "/recovery", "/config.msi",
        "/msocache", "/perflogs", "/\$winreagent", "/boot", "/efi",
        "/pagefile.sys", "/hiberfil.sys", "/swapfile.sys"
    )

    private val blockedGeminiConfigSuffixes: List<String> = listOf(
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
    )

    private val sensitiveExactBaseNames: Set<String> = setOf(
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
    )

    private val blockedSecretExtensions: Set<String> = setOf(
        "pem", "p12", "pfx", "jks", "keystore", "kdbx", "ppk"
    )

    private val sensitiveKeyKeywords: List<String> = listOf(
        "id_", "private", "secret", "tls", "ssl", "server", "client",
        "cert", "ca", "rsa", "ecdsa", "ed25519", "dsa", "priv", "domain", "host",
        "storage", "account", "master", "encrypt", "auth", "token", "cred", "api"
    )

    /**
     * Classifies a tapped local/gateway file link into an actionable route or [LocalFileLinkRoute.BlockedOrIgnored].
     * External `http(s)` web links and `sidecar://` links must be handled before invoking this router.
     */
    fun route(rawUri: String, rawTitle: String = ""): LocalFileLinkRoute {
        val clean = rawUri.trim()
        if (clean.isEmpty()) return LocalFileLinkRoute.BlockedOrIgnored

        val lower = clean.lowercase()
        val isWindowsDrivePath = windowsDrivePrefixRegex.containsMatchIn(clean)
        val scheme = if (isWindowsDrivePath) {
            null
        } else {
            schemePrefixRegex.find(clean)?.groupValues?.getOrNull(1)?.lowercase()
        }

        val isFileScheme = scheme == "file"
        val isGatewayRawOrArtifact = when (scheme) {
            "http", "https" -> lower.contains("/api/v1/files/raw") || lower.contains("/static/artifacts/")
            null -> lower.startsWith("/api/v1/files/raw") || lower.startsWith("/static/artifacts/")
            else -> false
        }

        // Strict scheme allowlist: block javascript:, data:, intent:, content:, smb:, ftp:, external http(s), etc.
        if (scheme != null && !isFileScheme && !isGatewayRawOrArtifact) {
            return LocalFileLinkRoute.BlockedOrIgnored
        }

        if (isFileScheme) {
            if (!clean.startsWith("file://", ignoreCase = true)) {
                return LocalFileLinkRoute.BlockedOrIgnored
            }
            val afterScheme = clean.substring(7)
            // Validate file:// authority: allow empty (file:///...), localhost (file://localhost/...),
            // home shorthand (file://~/...), or two-slash Windows drive paths (file://D:/...).
            if (!afterScheme.startsWith("/") &&
                !afterScheme.startsWith("~/") &&
                !afterScheme.startsWith("localhost/", ignoreCase = true) &&
                !windowsDrivePrefixRegex.containsMatchIn(afterScheme)
            ) {
                return LocalFileLinkRoute.BlockedOrIgnored
            }
        }

        val uriParam = extractUriQueryParam(clean)
        val effectivePath = when {
            !uriParam.isNullOrBlank() -> stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(uriParam))
            scheme == "http" || scheme == "https" -> {
                val withoutScheme = clean.substringAfter("://")
                val pathPart = if (withoutScheme.contains('/')) "/" + withoutScheme.substringAfter('/') else ""
                stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(pathPart))
            }
            else -> stripQueryFragmentAndLineSuffix(decodeUpToTwoPasses(clean))
        }

        val uriFileName = FileIconResolver.extractFileNameFromUri(clean)
        val decodedTitle = decodePercentPreservingPlus(rawTitle).trim()
        val displayTitle = decodedTitle.ifBlank { uriFileName }
        val effectiveFileName = uriFileName.ifBlank { displayTitle }

        // Security gate: ALWAYS block sensitive paths, traversal, credential files, and OS dirs first.
        val rawToInspect = when {
            !uriParam.isNullOrBlank() -> uriParam
            scheme == "http" || scheme == "https" -> effectivePath
            else -> clean
        }
        if (isSensitiveOrUnsafePath(rawToInspect, effectivePath, effectiveFileName)) {
            return LocalFileLinkRoute.BlockedOrIgnored
        }

        // Block scripts & OS executables before any preview/fallback branch.
        if (FileIconResolver.isScriptFile(clean) ||
            FileIconResolver.isBlockedExecutableFile(clean) ||
            (uriFileName.isEmpty() && (FileIconResolver.isScriptFile(displayTitle) || FileIconResolver.isBlockedExecutableFile(displayTitle)))
        ) {
            return LocalFileLinkRoute.BlockedOrIgnored
        }

        val ext = FileIconResolver.extractSafeExtension(clean)
            .ifEmpty { FileIconResolver.extractSafeExtension(effectiveFileName) }
        if (ext.isNotEmpty() && (FileIconResolver.isScriptFile("a.$ext") || FileIconResolver.isBlockedExecutableFile("a.$ext"))) {
            return LocalFileLinkRoute.BlockedOrIgnored
        }

        // 1. ZIP & WeChat chat archives
        val isZipFile = ext == "zip" || lower.endsWith(".zip") || effectiveFileName.lowercase().endsWith(".zip") ||
            lower.contains(".zip?") || lower.contains(".zip#")
        if (isZipFile) {
            return if (FileIconResolver.isWeChatChatArchive(effectiveFileName) || FileIconResolver.isWeChatChatArchive(clean)) {
                LocalFileLinkRoute.WeChatArchive(clean, effectiveFileName)
            } else {
                LocalFileLinkRoute.DownloadAndPreview(clean, effectiveFileName, displayTitle)
            }
        }

        // 2. Explicit previewable documents, configs, images, video & audio
        if (FileIconResolver.isPreviewableDocument(clean) ||
            FileIconResolver.isPreviewableDocument(effectiveFileName)
        ) {
            return LocalFileLinkRoute.DownloadAndPreview(clean, effectiveFileName, displayTitle)
        }

        // 3. Markdown, LaTeX & Plan/Brain Artifacts
        val isMdOrLatex = FileIconResolver.isMarkdownDocument(clean) ||
            FileIconResolver.isMarkdownDocument(effectiveFileName) ||
            LaTeXDocumentConverter.isLatexDocumentPath(clean) ||
            LaTeXDocumentConverter.isLatexDocumentPath(effectiveFileName)
        val isArtifactHint = lower.contains("/brain/") || lower.contains("/static/artifacts/") ||
            lower.contains("implementation_plan") || lower.contains("walkthrough")
        if (isMdOrLatex || (isArtifactHint && ext.isEmpty())) {
            val docTitle = when {
                rawTitle.isNotBlank() && !FileIconResolver.isMarkdownDocument(rawTitle) -> rawTitle
                lower.contains("walkthrough") -> "Walkthrough"
                lower.contains("implementation_plan") -> "Implementation Plan"
                rawTitle.isNotBlank() -> rawTitle
                else -> effectiveFileName
            }
            return LocalFileLinkRoute.MarkdownViewer(clean, docTitle)
        }

        // 4. Safe fallback download branch for other non-script, non-directory file:// or gateway raw files
        val isFallbackEligibleTarget = isFileScheme || isGatewayRawOrArtifact ||
            clean.startsWith("/") || clean.startsWith("~/") || isWindowsDrivePath
        val rawPathBeforeQuery = stripQueryAndFragmentOnly(decodeUpToTwoPasses(uriParam ?: clean))
        val isDirectoryPath = rawPathBeforeQuery.endsWith("/") || rawPathBeforeQuery.endsWith("\\")
        val hasValidFileName = effectiveFileName.isNotBlank() &&
            effectiveFileName != "." &&
            effectiveFileName != ".." &&
            !effectiveFileName.equals("raw", ignoreCase = true)

        if (isFallbackEligibleTarget && !isDirectoryPath && hasValidFileName && ext.isNotEmpty()) {
            return LocalFileLinkRoute.DownloadAndPreview(clean, effectiveFileName, displayTitle)
        }

        return LocalFileLinkRoute.BlockedOrIgnored
    }

    fun isSensitiveOrUnsafePath(
        rawUri: String,
        effectivePath: String = rawUri,
        decodedFileName: String = ""
    ): Boolean {
        val candidates = listOf(rawUri, decodeUpToTwoPasses(rawUri), effectivePath, decodedFileName)
        for (cand in candidates) {
            if (cand.contains('\u0000') || cand.contains('\r') || cand.contains('\n')) {
                return true
            }
            val lowerCand = cand.lowercase()
            if (lowerCand.contains("%00") || lowerCand.contains("%0a") || lowerCand.contains("%0d")) {
                return true
            }
        }

        val decodedRaw = decodeUpToTwoPasses(rawUri)
        val normalized = normalizeSlashPath(effectivePath)
        val lowerNorm = normalized.lowercase()

        if (hasParentTraversalSegment(decodedRaw) || hasParentTraversalSegment(normalized)) {
            return true
        }

        val rawNoFileScheme = stripFileSchemePrefix(decodedRaw)
        if (rawNoFileScheme.startsWith("""\\.\""") ||
            rawNoFileScheme.startsWith("""\\?\""") ||
            rawNoFileScheme.startsWith("//./") ||
            rawNoFileScheme.startsWith("//?/") ||
            rawNoFileScheme.startsWith("""\\""") ||
            rawNoFileScheme.startsWith("//")
        ) {
            return true
        }

        if (hasNtfsAlternateDataStream(normalized)) {
            return true
        }

        for (prefix in blockedSystemDirPrefixes) {
            if (lowerNorm == prefix || lowerNorm.startsWith("$prefix/")) {
                return true
            }
        }

        if (isBlockedWindowsSystemPath(lowerNorm)) {
            return true
        }

        val paddedPath = if (lowerNorm.startsWith("/")) lowerNorm else "/$lowerNorm"
        for (sd in sensitiveDirSubstrings) {
            val trimmedDir = sd.trimEnd('/')
            if (paddedPath.contains(sd) || paddedPath.endsWith(trimmedDir)) {
                return true
            }
        }

        for (suffix in blockedGeminiConfigSuffixes) {
            if (paddedPath.endsWith(suffix)) {
                return true
            }
        }

        val rawBaseName = lastPathSegment(normalized).lowercase()
        val preHashBaseName = rawBaseName.substringBefore('#')
        val baseCandidates = listOf(rawBaseName, rawBaseName.trim('.', ' '), preHashBaseName, preHashBaseName.trim('.', ' '))
            .filter { it.isNotEmpty() }
            .distinct()
        for (candName in baseCandidates) {
            if (candName in sensitiveExactBaseNames) {
                return true
            }
            if (candName.startsWith(".env.") ||
                candName.startsWith("id_rsa") ||
                candName.startsWith("id_ed25519") ||
                candName.startsWith("mcp_config.json")
            ) {
                return true
            }
            val ext = FileIconResolver.extractSafeExtension(candName)
            if (ext in blockedSecretExtensions) {
                return true
            }
            // .key is permitted for Keynote decks (e.g. Q4_Deck.key) while blocking credential/TLS keys.
            if (candName.endsWith(".key")) {
                if (sensitiveKeyKeywords.any { kw -> candName.contains(kw) }) {
                    return true
                }
            }
        }

        return false
    }

    private fun extractUriQueryParam(raw: String): String? {
        val query = raw.substringAfter('?', "").substringBefore('#')
        if (query.isEmpty()) return null
        return query.split('&')
            .firstOrNull { it.startsWith("uri=") }
            ?.substringAfter("uri=")
            ?.takeIf { it.isNotBlank() }
    }

    private fun decodePercentPreservingPlus(raw: String): String {
        if (!raw.contains('%')) return raw
        return try {
            URLDecoder.decode(raw.replace("+", "%2B"), "UTF-8")
        } catch (_: Exception) {
            raw
        }
    }

    private fun decodeUpToTwoPasses(raw: String): String {
        val pass1 = decodePercentPreservingPlus(raw)
        if (pass1 == raw) return raw
        return decodePercentPreservingPlus(pass1)
    }

    private fun stripQueryAndFragmentOnly(raw: String): String {
        return stripTrailingLocalLocationSuffix(raw)
    }

    private fun stripQueryFragmentAndLineSuffix(raw: String): String {
        val base = stripQueryAndFragmentOnly(raw)
        return base.replace(lineSuffixRegex, "").trim(' ', '\t', '\n', '\r', '`', '\'', '"')
    }

    private fun stripFileSchemePrefix(raw: String): String {
        val trimmed = raw.trim()
        return if (trimmed.startsWith("file://", ignoreCase = true)) {
            trimmed.substring(7)
        } else {
            trimmed
        }
    }

    private fun normalizeSlashPath(raw: String): String {
        var s = stripFileSchemePrefix(raw).replace('\\', '/')
        if (s.startsWith("localhost/", ignoreCase = true)) {
            s = s.substring("localhost".length)
        }
        if (s.length >= 4 && s[0] == '/' && s[1].isLetter() && s[2] == ':' && s[3] == '/') {
            s = s.substring(1)
        }
        while (s.length > 1 && s.endsWith("/")) {
            s = s.dropLast(1)
        }
        return s
    }

    private fun lastPathSegment(path: String): String {
        val normalized = path.replace('\\', '/').trim('/')
        if (normalized.isEmpty()) return ""
        return normalized.substringAfterLast('/')
    }

    private fun hasParentTraversalSegment(raw: String): Boolean {
        val stripped = stripQueryAndFragmentOnly(stripFileSchemePrefix(raw))
        return stripped.split('/', '\\').any { it == ".." }
    }

    private fun hasNtfsAlternateDataStream(slashPath: String): Boolean {
        val rest = when {
            slashPath.length >= 2 && slashPath[0].isLetter() && slashPath[1] == ':' -> slashPath.substring(2)
            slashPath.length >= 3 && slashPath[0] == '/' && slashPath[1].isLetter() && slashPath[2] == ':' -> slashPath.substring(3)
            else -> slashPath
        }
        return rest.split('/').any { it.contains(':') }
    }

    private fun isBlockedWindowsSystemPath(lowerSlash: String): Boolean {
        if (lowerSlash.length < 3 || !lowerSlash[0].isLetter() || lowerSlash[1] != ':') {
            return false
        }
        val rest = lowerSlash.substring(2)
        return blockedWindowsSystemPrefixes.any { prefix ->
            rest == prefix || rest.startsWith("$prefix/")
        }
    }
}
