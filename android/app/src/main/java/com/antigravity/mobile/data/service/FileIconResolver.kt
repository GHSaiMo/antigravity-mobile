package com.antigravity.mobile.data.service

import androidx.compose.ui.graphics.Color

data class FileTypeInfo(
    val displayName: String,
    val color: Color,
    val glyph: String = ""
)

/**
 * 1:1 Kotlin port of iOS FileIconResolver.swift with complete file icon mappings and script access filtering.
 * Maps 640+ filenames and 370+ extensions to file icon asset names matching ios/Antigravity/Assets.xcassets/FileIcons.
 */
object FileIconResolver {

    private val lineSuffixRegex = Regex(""":(?:L?\d+(?:-[a-zA-Z]?\d+)?|\d+(?::\d+)?)$""")
    private val urlSchemeRegex = Regex("""^[a-zA-Z][a-zA-Z0-9+-.]*://""")
    private val safeExtensionRegex = Regex("""^[a-zA-Z0-9]{1,16}$""")

    private fun decodePercentPreservingPlus(raw: String): String {
        if (!raw.contains('%')) return raw
        return try {
            java.net.URLDecoder.decode(raw.replace("+", "%2B"), "UTF-8")
        } catch (_: Exception) {
            raw
        }
    }

    /**
     * Extracts the underlying file path from a local path, `file://` URI, or gateway
     * `/api/v1/files/raw?uri=...` URL, stripping fragments, query parameters, and `:L10` line suffixes.
     */
    fun extractCleanFilePath(rawUri: String): String {
        val trimmed = rawUri.trim().trim('`', '\'', '"')
        if (trimmed.isEmpty()) return ""

        val queryPart = trimmed.substringAfter('?', "").substringBefore('#')
        val effective = if (queryPart.isNotEmpty()) {
            val uriParam = queryPart.split('&')
                .firstOrNull { it.startsWith("uri=") }
                ?.substringAfter("uri=")
                ?.takeIf { it.isNotBlank() }
            if (uriParam != null) decodePercentPreservingPlus(uriParam) else trimmed
        } else {
            trimmed
        }

        var path = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(effective)
        path = path.replace(lineSuffixRegex, "").trim().trimEnd('/')
        return path
    }

    /**
     * Extracts the actual filename segment from a file path or URI (unwrapping `/api/v1/files/raw?uri=...`).
     * Returns empty string if no usable filename is present (e.g. bare `/api/v1/files/raw` or root URL).
     */
    fun extractFileNameFromUri(rawUri: String): String {
        val cleanPath = extractCleanFilePath(rawUri)
        if (cleanPath.isEmpty()) return ""
        val withoutScheme = when {
            cleanPath.startsWith("file://", ignoreCase = true) -> cleanPath.substring(7)
            urlSchemeRegex.containsMatchIn(cleanPath) -> {
                val afterScheme = cleanPath.substringAfter("://")
                if (!afterScheme.contains('/')) return ""
                afterScheme.substringAfter('/')
            }
            else -> cleanPath
        }.trimEnd('/')
        if (withoutScheme.isEmpty()) return ""
        val segment = decodePercentPreservingPlus(withoutScheme.substringAfterLast('/')).trim()
        if (segment.isEmpty() || segment == "raw" || segment == "." || segment == "..") return ""
        return segment
    }

    /**
     * Extracts a clean alphanumeric file extension (`[a-zA-Z0-9]{1,16}`) from a filename or URI.
     * Rejects malformed suffixes caused by descriptive link titles (e.g. `html)`, `7 报告`, `pdf (新)`).
     */
    fun extractSafeExtension(pathOrName: String): String {
        val trimmed = pathOrName.trim().trim('`', '\'', '"')
        if (trimmed.isEmpty()) return ""
        val candidateName = if (trimmed.contains('/') || trimmed.contains('?') || trimmed.contains('#') || urlSchemeRegex.containsMatchIn(trimmed)) {
            extractFileNameFromUri(trimmed)
        } else {
            trimmed.replace(lineSuffixRegex, "").trim()
        }
        val dotIdx = candidateName.lastIndexOf('.')
        if (dotIdx <= 0 || dotIdx >= candidateName.lastIndex) return ""
        val ext = candidateName.substring(dotIdx + 1)
        return if (safeExtensionRegex.matches(ext)) ext.lowercase() else ""
    }

    private val scriptExtensions = setOf(
        "go", "py", "pyw", "js", "mjs", "cjs", "ts", "mts", "cts", "jsx", "tsx",
        "kt", "kts", "swift", "java", "c", "h", "cpp", "cc", "cxx", "hpp", "hxx",
        "cs", "rs", "rb", "php", "sh", "bash", "zsh", "fish", "bat", "cmd", "ps1",
        "dart", "vue", "svelte", "lua", "r", "scala", "clj", "hs", "ex", "exs",
        "erl", "hrl", "zig", "nim", "sol", "proto", "sql", "gradle", "diff", "patch"
    )

    private val blockedExecutableExtensions = setOf(
        "csh", "tcsh", "ksh", "command", "psm1", "psd1",
        "vbs", "vbe", "wsf", "wsh", "hta", "awk", "sed", "pl", "pm",
        "scpt", "applescript",
        "msp", "dll", "so", "dylib", "com", "scr", "pif", "lnk", "reg",
        "app"
    )

    val fullBleedSquareIcons: Set<String> = setOf(
        "file_icon_wechat"
    )

    fun isFullBleedSquareIcon(iconName: String?): Boolean =
        iconName != null && iconName in fullBleedSquareIcons

    private val documentExtensions = listOf(
        ".pdf", ".pptx", ".ppt", ".key", ".docx", ".doc", ".xlsx", ".xls",
        ".numbers", ".pages", ".html", ".htm", ".txt", ".csv", ".json", ".log", ".ipynb",
        ".rtf", ".odt", ".ods", ".odp", ".epub", ".mrs", ".srs",
        ".conf", ".cfg", ".ini", ".yaml", ".yml", ".toml", ".xml", ".ovpn",
        ".properties", ".plist", ".pac", ".list", ".rules",
        ".sgmodule", ".stoverride", ".snippet",
        ".tsv", ".jsonl", ".ndjson", ".jsonc", ".json5",
        ".srt", ".vtt", ".ass", ".sub",
        ".ics", ".vcf", ".gpx", ".kml"
    )

    private val imageExtensions = listOf(
        ".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif", ".bmp", ".svg", ".ico", ".tiff", ".tif"
    )

    private val videoExtensions = listOf(
        ".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".3gp", ".ts", ".flv"
    )

    private val audioExtensions = listOf(
        ".m4a", ".mp3", ".wav", ".aac", ".caf", ".flac", ".ogg", ".oga", ".opus", ".amr", ".wma"
    )

    private val allPreviewExtensions = documentExtensions + imageExtensions + videoExtensions + audioExtensions

    /**
     * Checks whether a file path or URL represents an image format.
     * Also inspects the `uri` query parameter on gateway `/api/v1/files/raw?uri=...` URLs.
     */
    fun isImage(pathOrName: String): Boolean {
        val trimmed = pathOrName.trim().trim('`', '\'', '"')
        if (trimmed.isEmpty()) return false
        var str = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(trimmed)
        str = str.replace(lineSuffixRegex, "").trim()
        val lower = str.lowercase()
        if (imageExtensions.any { ext -> lower.endsWith(ext) }) return true

        val queryPart = trimmed.substringAfter('?', "").substringBefore('#')
        if (queryPart.isNotEmpty()) {
            val uriParam = queryPart.split('&')
                .firstOrNull { it.startsWith("uri=") }
                ?.substringAfter("uri=")
            if (!uriParam.isNullOrEmpty()) {
                val decoded = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(
                    decodePercentPreservingPlus(uriParam)
                ).replace(lineSuffixRegex, "").trim().lowercase()
                return imageExtensions.any { ext -> decoded.endsWith(ext) }
            }
        }
        return false
    }

    /**
     * Checks whether a file path or URL represents an audio format.
     */
    fun isAudio(pathOrName: String): Boolean {
        var str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        str = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(str)
        str = str.replace(lineSuffixRegex, "").trim()
        val lower = str.lowercase()
        return audioExtensions.any { ext -> lower.endsWith(ext) }
    }

    /**
     * Checks whether a file path or URL represents a previewable binary document, image, or video
     * (e.g. PDF, Office documents, JPEG/PNG images, MP4 videos).
     * These must be previewed via downloadAndPreviewDocument rather than the text-based Markdown viewer.
     */
    fun isPreviewableDocument(pathOrName: String): Boolean {
        val str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        val lower = str.lowercase()
        val pathLower = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(lower).replace(lineSuffixRegex, "")
        if (allPreviewExtensions.any { ext ->
                pathLower.endsWith(ext) || lower.endsWith(ext) || lower.contains("$ext?") || lower.contains("$ext#")
            }
        ) {
            return true
        }
        val cleanPathLower = extractCleanFilePath(str).lowercase()
        if (cleanPathLower.isNotEmpty() && cleanPathLower != pathLower) {
            return allPreviewExtensions.any { ext -> cleanPathLower.endsWith(ext) }
        }
        return false
    }

    /**
     * Checks whether a file path or URL represents a video file.
     */
    fun isVideo(pathOrName: String): Boolean {
        var str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        val lower = str.lowercase()
        return videoExtensions.any { ext ->
            lower.endsWith(ext) || lower.contains("$ext?") || lower.contains("$ext#")
        }
    }

    private val weChatTimestampZipRegex = Regex("""^聊天记录_\d{8}_\d{6}\.zip$""", RegexOption.IGNORE_CASE)
    private val weChatHashPrefixInlineRegex = Regex(
        """(?<![0-9a-fA-F])[0-9a-f]{16}-(聊天记录[^\s/`'"<>\(\)\[\]，。；：、！？]*?\.zip)""",
        RegexOption.IGNORE_CASE
    )

    private fun stripHexCollisionPrefix(name: String): String {
        if (name.length > 17 && name[16] == '-' && name.substring(0, 16).all { it in '0'..'9' || it in 'a'..'f' }) {
            return name.substring(17)
        }
        return name
    }

    /**
     * Matches WeChat exported chat archive filenames (e.g. `聊天记录_20261118_003107.zip` or `聊天记录*.zip`),
     * stripping the gateway's optional `<16-hex>-` collision prefix first.
     */
    fun isWeChatChatArchive(pathOrName: String): Boolean {
        var str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        if (str.startsWith("file://")) str = str.removePrefix("file://")
        str = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(str)
        val base = stripHexCollisionPrefix(str.substringAfterLast('/').substringAfterLast('\\'))
        val lower = base.lowercase()
        if (!lower.endsWith(".zip")) return false
        if (weChatTimestampZipRegex.matches(base)) return true
        return base.startsWith("聊天记录")
    }

    /**
     * Strips the gateway's `<16-hex>-` collision prefix from WeChat chat archive display references
     * without altering underlying link destination URLs.
     */
    fun strippingWeChatDisplayPrefix(text: String): String {
        if (!text.contains("聊天记录") || !text.contains('-')) return text
        if (isWeChatChatArchive(text)) {
            val slashIdx = maxOf(text.lastIndexOf('/'), text.lastIndexOf('\\'))
            if (slashIdx >= 0) {
                val dir = text.substring(0, slashIdx + 1)
                val base = text.substring(slashIdx + 1)
                val stripped = stripHexCollisionPrefix(base)
                if (stripped != base) return dir + stripped
            } else {
                val stripped = stripHexCollisionPrefix(text)
                if (stripped != text) return stripped
            }
        }
        return weChatHashPrefixInlineRegex.replace(text, "$1")
    }

    /**
     * Resolves the asset image name for a given file name, path, or URL (1:1 with iOS FileIconResolver.resolveIcon).
     */
    fun resolveIcon(pathOrName: String): String? {
        var str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return null

        if (isWeChatChatArchive(str)) {
            return "file_icon_wechat"
        }

        val lower = str.lowercase()
        if (lower.contains("github.com") || lower.contains("raw.githubusercontent.com") || lower.startsWith("git@github.com:") || lower == "github" || lower == ".github" || lower == "github-issues") {
            return "file_icon_github"
        }

        // Strip URL scheme if present (e.g. file:///path/to/file.go -> /path/to/file.go)
        if (str.startsWith("file://")) {
            str = str.removePrefix("file://")
        } else {
            val match = urlSchemeRegex.find(str)
            if (match != null) {
                str = str.substring(match.range.last + 1)
            }
        }

        // Strip genuine trailing location fragments (#L173-L179, #anchor) while preserving literal '#' in paths
        str = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(str)

        // Strip trailing line/column specifiers (e.g. :123, :123:45, :L123-L145)
        str = str.replace(lineSuffixRegex, "")
        str = str.trim().trim('`', '\'', '"', ' ', '\t', '\n', '\r')
        if (str.isEmpty()) return null

        val fileName = str.substringAfterLast('/').substringAfterLast('\\').lowercase()
        fileNames[fileName]?.let { return it }

        val ext = if (fileName.contains('.')) fileName.substringAfterLast('.') else ""
        if (ext.isNotEmpty()) {
            fileExtensions[ext]?.let { return it }
        }

        return null
    }

    /**
     * Checks whether a file path or URL represents a script/source code file.
     * Also unwraps gateway `/api/v1/files/raw?uri=...` URLs so wrapped scripts stay filtered.
     */
    fun isScriptFile(pathOrName: String): Boolean {
        return extractExtensionsForSafetyCheck(pathOrName).any { it in scriptExtensions }
    }

    /**
     * Checks whether a file path or URL represents an OS executable, installer, or automation script
     * that must never be downloaded or auto-executed from chat links.
     */
    fun isBlockedExecutableFile(pathOrName: String): Boolean {
        return extractExtensionsForSafetyCheck(pathOrName).any {
            it in scriptExtensions || it in blockedExecutableExtensions
        }
    }

    private fun extractExtensionsForSafetyCheck(pathOrName: String): List<String> {
        val clean = extractCleanFilePath(pathOrName)
        var str = if (clean.isNotEmpty()) clean else pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return emptyList()
        if (str.startsWith("file://", ignoreCase = true)) str = str.substring(7)
        val candidates = listOf(
            LocalFileLinkRouter.stripTrailingLocalLocationSuffix(str),
            str.substringBefore('#').substringBefore('?')
        ).distinct()
        return candidates.mapNotNull { cand ->
            val stripped = cand.replace(lineSuffixRegex, "").trim()
            val fileName = stripped.substringAfterLast('/').substringAfterLast('\\').lowercase()
            val dotIdx = fileName.lastIndexOf('.')
            if (dotIdx <= 0 || dotIdx >= fileName.lastIndex) null else fileName.substring(dotIdx + 1)
        }.distinct()
    }

    private val markdownExtensions = listOf(".md", ".markdown", ".rmd", ".rmarkdown")

    /**
     * Checks whether a file path, filename, or gateway `/api/v1/files/raw?uri=...` URL points to a Markdown document.
     */
    fun isMarkdownDocument(pathOrName: String): Boolean {
        val str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        val lower = str.lowercase()
        val pathLower = LocalFileLinkRouter.stripTrailingLocalLocationSuffix(lower).replace(lineSuffixRegex, "")
        val cleanPathLower = extractCleanFilePath(str).lowercase()
        return markdownExtensions.any { ext ->
            pathLower.endsWith(ext) || cleanPathLower.endsWith(ext)
        }
    }

    /**
     * Checks whether a file is an accessible document, presentation, sheet, or image.
     */
    fun isAccessibleDocument(pathOrName: String): Boolean {
        val str = pathOrName.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return false
        val lower = str.lowercase()
        val cleanPathLower = extractCleanFilePath(str).lowercase()

        // Markdown and plan artifacts
        if (isMarkdownDocument(str) ||
            lower.contains("/brain/") || lower.contains("/static/artifacts/") ||
            cleanPathLower.contains("/brain/") || cleanPathLower.contains("/static/artifacts/") ||
            lower.contains("implementation_plan") || lower.contains("walkthrough")
        ) {
            return true
        }

        return isPreviewableDocument(str)
    }

    // --- Legacy resolver for CodeBlockView backward compatibility ---

    private val defaultInfo = FileTypeInfo(
        displayName = "CODE",
        color = Color(0xFF9DA5B4)
    )

    fun resolve(tagOrPath: String): FileTypeInfo {
        var str = tagOrPath.trim().trim('`', '\'', '"')
        if (str.isEmpty()) return defaultInfo
        if (str.startsWith("file://")) str = str.removePrefix("file://")
        if (str.contains('#')) str = str.substringBefore('#')
        if (str.contains('?')) str = str.substringBefore('?')
        str = str.replace(lineSuffixRegex, "").trim()

        val lower = str.lowercase()
        val filename = lower.substringAfterLast('/').substringAfterLast('\\')

        specialCodeBlockNames[filename]?.let { return it }

        val ext = if (filename.contains('.')) filename.substringAfterLast('.') else filename
        extensionColorMap[ext]?.let { return it }

        return FileTypeInfo(
            displayName = str.uppercase(),
            color = Color(0xFF9DA5B4)
        )
    }

    private val specialCodeBlockNames = mapOf(
        "dockerfile" to FileTypeInfo("Dockerfile", Color(0xFF2496ED), "🐳"),
        "docker-compose.yml" to FileTypeInfo("Docker Compose", Color(0xFF2496ED), "🐳"),
        "docker-compose.yaml" to FileTypeInfo("Docker Compose", Color(0xFF2496ED), "🐳"),
        "makefile" to FileTypeInfo("Makefile", Color(0xFF427819), "⚙️"),
        "cmakelists.txt" to FileTypeInfo("CMake", Color(0xFF064F8C), "⚙️"),
        "package.json" to FileTypeInfo("npm Package", Color(0xFFCB3837), "📦"),
        "package-lock.json" to FileTypeInfo("npm Lock", Color(0xFFCB3837), "🔒"),
        "pnpm-lock.yaml" to FileTypeInfo("pnpm Lock", Color(0xFFF69220), "🔒"),
        "yarn.lock" to FileTypeInfo("Yarn Lock", Color(0xFF2C8EBB), "🔒"),
        "cargo.toml" to FileTypeInfo("Cargo Manifest", Color(0xFFDEA584), "🦀"),
        "cargo.lock" to FileTypeInfo("Cargo Lock", Color(0xFFDEA584), "🔒"),
        "gemfile" to FileTypeInfo("Gemfile", Color(0xFFCC342D), "💎"),
        "gemfile.lock" to FileTypeInfo("Gemfile Lock", Color(0xFFCC342D), "🔒"),
        "podfile" to FileTypeInfo("CocoaPods", Color(0xFFEE3322), "📦"),
        "podfile.lock" to FileTypeInfo("Pods Lock", Color(0xFFEE3322), "🔒"),
        "build.gradle" to FileTypeInfo("Gradle Build", Color(0xFF02303A), "🐘"),
        "build.gradle.kts" to FileTypeInfo("Gradle Kotlin", Color(0xFF7F52FF), "🐘"),
        "settings.gradle" to FileTypeInfo("Gradle Settings", Color(0xFF02303A), "🐘"),
        "settings.gradle.kts" to FileTypeInfo("Gradle Settings", Color(0xFF7F52FF), "🐘"),
        ".gitignore" to FileTypeInfo("Git Ignore", Color(0xFFF05032), "🙈"),
        ".gitattributes" to FileTypeInfo("Git Attributes", Color(0xFFF05032), "🏷️"),
        ".env" to FileTypeInfo("Environment", Color(0xFFECD53F), "🔑"),
        ".eslintrc" to FileTypeInfo("ESLint", Color(0xFF4B32C3), "⚡"),
        ".prettierrc" to FileTypeInfo("Prettier", Color(0xFF56B3B4), "✨"),
        "tsconfig.json" to FileTypeInfo("TS Config", Color(0xFF3178C6), "⚙️"),
        "composer.json" to FileTypeInfo("Composer", Color(0xFF885630), "🎼"),
        "composer.lock" to FileTypeInfo("Composer Lock", Color(0xFF885630), "🔒"),
        "pubspec.yaml" to FileTypeInfo("Flutter Pubspec", Color(0xFF0175C2), "🐦"),
        "pubspec.lock" to FileTypeInfo("Pubspec Lock", Color(0xFF0175C2), "🔒"),
        "mix.exs" to FileTypeInfo("Elixir Mix", Color(0xFF6E4A7E), "💧"),
        "mix.lock" to FileTypeInfo("Mix Lock", Color(0xFF6E4A7E), "🔒"),
        "flake.nix" to FileTypeInfo("Nix Flake", Color(0xFF5277C3), "❄️"),
        "flake.lock" to FileTypeInfo("Flake Lock", Color(0xFF5277C3), "🔒"),
        "caddyfile" to FileTypeInfo("Caddyfile", Color(0xFF22B24C), "🌐"),
        "nginx.conf" to FileTypeInfo("Nginx Conf", Color(0xFF009639), "🌐"),
        "justfile" to FileTypeInfo("Justfile", Color(0xFF6C757D), "⚙️"),
        "earthfile" to FileTypeInfo("Earthly", Color(0xFF30B77D), "🌍"),
        "procfile" to FileTypeInfo("Procfile", Color(0xFF673AB7), "⚡"),
        "brewfile" to FileTypeInfo("Homebrew", Color(0xFFFBB040), "🍺"),
        "vagrantfile" to FileTypeInfo("Vagrantfile", Color(0xFF1563FF), "📦"),
        "pyproject.toml" to FileTypeInfo("Python Project", Color(0xFF3776AB), "🐍"),
        "poetry.lock" to FileTypeInfo("Poetry Lock", Color(0xFF3776AB), "🔒"),
        "pipfile" to FileTypeInfo("Pipfile", Color(0xFF3776AB), "🐍"),
        "pipfile.lock" to FileTypeInfo("Pipfile Lock", Color(0xFF3776AB), "🔒"),
        "requirements.txt" to FileTypeInfo("Requirements", Color(0xFF3776AB), "📋"),
        "build.bazel" to FileTypeInfo("Bazel Build", Color(0xFF43A047), "💚"),
        "workspace.bazel" to FileTypeInfo("Bazel Workspace", Color(0xFF43A047), "💚"),
        "module.bazel" to FileTypeInfo("Bzlmod", Color(0xFF43A047), "💚"),
        "implementation_plan.md" to FileTypeInfo("Plan", Color(0xFF6366F1), "📋"),
        "walkthrough.md" to FileTypeInfo("Walkthrough", Color(0xFF10B981), "🚶")
    )

    private val extensionColorMap = mapOf(
        // JVM & Modern Mobile
        "kt" to FileTypeInfo("Kotlin", Color(0xFF7F52FF)),
        "kts" to FileTypeInfo("Kotlin Script", Color(0xFF7F52FF)),
        "kotlin" to FileTypeInfo("Kotlin", Color(0xFF7F52FF)),
        "java" to FileTypeInfo("Java", Color(0xFFE76F00)),
        "jar" to FileTypeInfo("Java Archive", Color(0xFFE76F00)),
        "scala" to FileTypeInfo("Scala", Color(0xFFDC322F)),
        "sc" to FileTypeInfo("Scala Script", Color(0xFFDC322F)),
        "groovy" to FileTypeInfo("Groovy", Color(0xFF4298B8)),
        "gvy" to FileTypeInfo("Groovy", Color(0xFF4298B8)),
        "clj" to FileTypeInfo("Clojure", Color(0xFF5881D8)),
        "cljs" to FileTypeInfo("ClojureScript", Color(0xFF5881D8)),
        "cljc" to FileTypeInfo("Clojure Common", Color(0xFF5881D8)),
        "edn" to FileTypeInfo("EDN", Color(0xFF5881D8)),
        "swift" to FileTypeInfo("Swift", Color(0xFFF05138)),
        "dart" to FileTypeInfo("Dart", Color(0xFF0175C2)),

        // Python & Data Science
        "py" to FileTypeInfo("Python", Color(0xFF3776AB)),
        "pyw" to FileTypeInfo("Python", Color(0xFF3776AB)),
        "python" to FileTypeInfo("Python", Color(0xFF3776AB)),
        "ipynb" to FileTypeInfo("Jupyter", Color(0xFFDA5B0B)),
        "r" to FileTypeInfo("R", Color(0xFF276DC3)),
        "rscript" to FileTypeInfo("R Script", Color(0xFF276DC3)),
        "rmd" to FileTypeInfo("R Markdown", Color(0xFF276DC3)),
        "julia" to FileTypeInfo("Julia", Color(0xFFA270BA)),
        "jl" to FileTypeInfo("Julia", Color(0xFFA270BA)),

        // JavaScript & TypeScript Ecosystem
        "ts" to FileTypeInfo("TypeScript", Color(0xFF3178C6)),
        "mts" to FileTypeInfo("TypeScript Module", Color(0xFF3178C6)),
        "cts" to FileTypeInfo("TypeScript CommonJS", Color(0xFF3178C6)),
        "typescript" to FileTypeInfo("TypeScript", Color(0xFF3178C6)),
        "tsx" to FileTypeInfo("React TSX", Color(0xFF007ACC)),
        "js" to FileTypeInfo("JavaScript", Color(0xFFF7DF1E)),
        "mjs" to FileTypeInfo("JavaScript Module", Color(0xFFF7DF1E)),
        "cjs" to FileTypeInfo("JavaScript CommonJS", Color(0xFFF7DF1E)),
        "javascript" to FileTypeInfo("JavaScript", Color(0xFFF7DF1E)),
        "jsx" to FileTypeInfo("React JSX", Color(0xFF61DAFB)),
        "vue" to FileTypeInfo("Vue", Color(0xFF41B883)),
        "svelte" to FileTypeInfo("Svelte", Color(0xFFFF3E00)),
        "astro" to FileTypeInfo("Astro", Color(0xFFFF5D01)),
        "mdx" to FileTypeInfo("MDX", Color(0xFF1B1F24)),
        "marko" to FileTypeInfo("Marko", Color(0xFF25D2FF)),
        "qml" to FileTypeInfo("QML", Color(0xFF41CD52)),

        // Systems & Compiled Languages
        "go" to FileTypeInfo("Go", Color(0xFF00ADD8)),
        "golang" to FileTypeInfo("Go", Color(0xFF00ADD8)),
        "rs" to FileTypeInfo("Rust", Color(0xFFDEA584), "🦀"),
        "rust" to FileTypeInfo("Rust", Color(0xFFDEA584), "🦀"),
        "c" to FileTypeInfo("C", Color(0xFF555555)),
        "h" to FileTypeInfo("C Header", Color(0xFF555555)),
        "cpp" to FileTypeInfo("C++", Color(0xFF00599C)),
        "c++" to FileTypeInfo("C++", Color(0xFF00599C)),
        "cc" to FileTypeInfo("C++", Color(0xFF00599C)),
        "cxx" to FileTypeInfo("C++", Color(0xFF00599C)),
        "hpp" to FileTypeInfo("C++ Header", Color(0xFF00599C)),
        "hxx" to FileTypeInfo("C++ Header", Color(0xFF00599C)),
        "cs" to FileTypeInfo("C#", Color(0xFF178600)),
        "c#" to FileTypeInfo("C#", Color(0xFF178600)),
        "csharp" to FileTypeInfo("C#", Color(0xFF178600)),
        "fs" to FileTypeInfo("F#", Color(0xFFB845FC)),
        "f#" to FileTypeInfo("F#", Color(0xFFB845FC)),
        "fsi" to FileTypeInfo("F# Interface", Color(0xFFB845FC)),
        "fsx" to FileTypeInfo("F# Script", Color(0xFFB845FC)),
        "vb" to FileTypeInfo("Visual Basic", Color(0xFF945DB7)),
        "zig" to FileTypeInfo("Zig", Color(0xFFF7A41D)),
        "nim" to FileTypeInfo("Nim", Color(0xFFFFC200)),
        "nims" to FileTypeInfo("Nim Script", Color(0xFFFFC200)),
        "d" to FileTypeInfo("D", Color(0xFFBA595E)),
        "di" to FileTypeInfo("D Interface", Color(0xFFBA595E)),
        "v" to FileTypeInfo("V", Color(0xFF4F87C4)),
        "vsh" to FileTypeInfo("V Script", Color(0xFF4F87C4)),
        "odin" to FileTypeInfo("Odin", Color(0xFF1389B0)),
        "cr" to FileTypeInfo("Crystal", Color(0xFF000100)),
        "crystal" to FileTypeInfo("Crystal", Color(0xFF000100)),
        "carbon" to FileTypeInfo("Carbon", Color(0xFF117766)),
        "m" to FileTypeInfo("Objective-C", Color(0xFF438EFF)),
        "objc" to FileTypeInfo("Objective-C", Color(0xFF438EFF)),
        "mm" to FileTypeInfo("Objective-C++", Color(0xFF00599C)),
        "objcpp" to FileTypeInfo("Objective-C++", Color(0xFF00599C)),
        "f" to FileTypeInfo("Fortran", Color(0xFF4D41B1)),
        "for" to FileTypeInfo("Fortran", Color(0xFF4D41B1)),
        "f90" to FileTypeInfo("Fortran 90", Color(0xFF4D41B1)),
        "f95" to FileTypeInfo("Fortran 95", Color(0xFF4D41B1)),
        "fortran" to FileTypeInfo("Fortran", Color(0xFF4D41B1)),
        "cob" to FileTypeInfo("COBOL", Color(0xFF005A9C)),
        "cbl" to FileTypeInfo("COBOL", Color(0xFF005A9C)),
        "cobol" to FileTypeInfo("COBOL", Color(0xFF005A9C)),
        "pas" to FileTypeInfo("Pascal", Color(0xFFE3F171)),
        "pp" to FileTypeInfo("Pascal", Color(0xFFE3F171)),
        "pascal" to FileTypeInfo("Pascal", Color(0xFFE3F171)),
        "delphi" to FileTypeInfo("Delphi", Color(0xFFE3F171)),
        "ada" to FileTypeInfo("Ada", Color(0xFF02F88C)),
        "adb" to FileTypeInfo("Ada Body", Color(0xFF02F88C)),
        "ads" to FileTypeInfo("Ada Spec", Color(0xFF02F88C)),

        // Functional & Scripting Languages
        "rb" to FileTypeInfo("Ruby", Color(0xFFCC342D), "💎"),
        "ruby" to FileTypeInfo("Ruby", Color(0xFFCC342D), "💎"),
        "php" to FileTypeInfo("PHP", Color(0xFF4F5D95)),
        "lua" to FileTypeInfo("Lua", Color(0xFF000080)),
        "hs" to FileTypeInfo("Haskell", Color(0xFF5E5086)),
        "lhs" to FileTypeInfo("Haskell", Color(0xFF5E5086)),
        "haskell" to FileTypeInfo("Haskell", Color(0xFF5E5086)),
        "ex" to FileTypeInfo("Elixir", Color(0xFF6E4A7E)),
        "exs" to FileTypeInfo("Elixir Script", Color(0xFF6E4A7E)),
        "elixir" to FileTypeInfo("Elixir", Color(0xFF6E4A7E)),
        "erl" to FileTypeInfo("Erlang", Color(0xFFB83998)),
        "hrl" to FileTypeInfo("Erlang Header", Color(0xFFB83998)),
        "erlang" to FileTypeInfo("Erlang", Color(0xFFB83998)),
        "ocaml" to FileTypeInfo("OCaml", Color(0xFFEE6A1A)),
        "ml" to FileTypeInfo("OCaml", Color(0xFFEE6A1A)),
        "mli" to FileTypeInfo("OCaml Header", Color(0xFFEE6A1A)),
        "elm" to FileTypeInfo("Elm", Color(0xFF60B5CC)),
        "purs" to FileTypeInfo("PureScript", Color(0xFF1D222D)),
        "purescript" to FileTypeInfo("PureScript", Color(0xFF1D222D)),
        "res" to FileTypeInfo("ReScript", Color(0xFFE6484F)),
        "rescript" to FileTypeInfo("ReScript", Color(0xFFE6484F)),
        "re" to FileTypeInfo("ReasonML", Color(0xFFDB4D3F)),
        "sml" to FileTypeInfo("Standard ML", Color(0xFFDC5B23)),
        "lisp" to FileTypeInfo("Lisp", Color(0xFF3FB68B)),
        "lsp" to FileTypeInfo("Lisp", Color(0xFF3FB68B)),
        "el" to FileTypeInfo("Emacs Lisp", Color(0xFF7F5AB6)),
        "emacs" to FileTypeInfo("Emacs Lisp", Color(0xFF7F5AB6)),
        "scheme" to FileTypeInfo("Scheme", Color(0xFF1E4AEC)),
        "scm" to FileTypeInfo("Scheme", Color(0xFF1E4AEC)),
        "ss" to FileTypeInfo("Scheme", Color(0xFF1E4AEC)),
        "racket" to FileTypeInfo("Racket", Color(0xFF3C5CAA)),
        "rkt" to FileTypeInfo("Racket", Color(0xFF3C5CAA)),
        "pl" to FileTypeInfo("Perl", Color(0xFF0298C3)),
        "pm" to FileTypeInfo("Perl Module", Color(0xFF0298C3)),
        "perl" to FileTypeInfo("Perl", Color(0xFF0298C3)),
        "raku" to FileTypeInfo("Raku", Color(0xFF000000)),
        "p6" to FileTypeInfo("Perl 6", Color(0xFF000000)),

        // Web Styling & Templates
        "html" to FileTypeInfo("HTML", Color(0xFFE34F26)),
        "htm" to FileTypeInfo("HTML", Color(0xFFE34F26)),
        "css" to FileTypeInfo("CSS", Color(0xFF1572B6)),
        "scss" to FileTypeInfo("SCSS", Color(0xFFCD6799)),
        "sass" to FileTypeInfo("Sass", Color(0xFFCD6799)),
        "less" to FileTypeInfo("Less", Color(0xFF1D365D)),
        "styl" to FileTypeInfo("Stylus", Color(0xFFFF6347)),
        "stylus" to FileTypeInfo("Stylus", Color(0xFFFF6347)),
        "postcss" to FileTypeInfo("PostCSS", Color(0xFFDD3A0A)),
        "tailwind" to FileTypeInfo("Tailwind", Color(0xFF38B2AC)),
        "tailwindcss" to FileTypeInfo("Tailwind", Color(0xFF38B2AC)),
        "pug" to FileTypeInfo("Pug", Color(0xFFA86454)),
        "jade" to FileTypeInfo("Jade", Color(0xFFA86454)),
        "hbs" to FileTypeInfo("Handlebars", Color(0xFFF7931E)),
        "handlebars" to FileTypeInfo("Handlebars", Color(0xFFF7931E)),
        "mustache" to FileTypeInfo("Mustache", Color(0xFF000000)),
        "jinja" to FileTypeInfo("Jinja", Color(0xFFB41717)),
        "jinja2" to FileTypeInfo("Jinja2", Color(0xFFB41717)),
        "j2" to FileTypeInfo("Jinja2", Color(0xFFB41717)),
        "twig" to FileTypeInfo("Twig", Color(0xFF84B700)),
        "liquid" to FileTypeInfo("Liquid", Color(0xFF4878FF)),
        "blade" to FileTypeInfo("Blade", Color(0xFFF05340)),
        "erb" to FileTypeInfo("ERB", Color(0xFFCC342D)),
        "haml" to FileTypeInfo("HAML", Color(0xFFECE2A9)),
        "slim" to FileTypeInfo("Slim", Color(0xFF2B2B2B)),

        // Shell & System Automation
        "sh" to FileTypeInfo("Shell", Color(0xFF4EAA25)),
        "bash" to FileTypeInfo("Bash", Color(0xFF4EAA25)),
        "zsh" to FileTypeInfo("Zsh", Color(0xFF4EAA25)),
        "shell" to FileTypeInfo("Shell", Color(0xFF4EAA25)),
        "fish" to FileTypeInfo("Fish", Color(0xFFD46A4C)),
        "ps1" to FileTypeInfo("PowerShell", Color(0xFF012456)),
        "pwsh" to FileTypeInfo("PowerShell", Color(0xFF012456)),
        "powershell" to FileTypeInfo("PowerShell", Color(0xFF012456)),
        "bat" to FileTypeInfo("Batch", Color(0xFFC1F12E)),
        "cmd" to FileTypeInfo("Command", Color(0xFFC1F12E)),
        "awk" to FileTypeInfo("AWK", Color(0xFF333333)),
        "sed" to FileTypeInfo("Sed", Color(0xFF4A4A4A)),
        "applescript" to FileTypeInfo("AppleScript", Color(0xFF1088E0)),
        "scpt" to FileTypeInfo("AppleScript", Color(0xFF1088E0)),
        "ahk" to FileTypeInfo("AutoHotkey", Color(0xFF245E1B)),
        "autohotkey" to FileTypeInfo("AutoHotkey", Color(0xFF245E1B)),
        "au3" to FileTypeInfo("AutoIt", Color(0xFF0078D7)),
        "vim" to FileTypeInfo("Vim Script", Color(0xFF019833)),
        "viml" to FileTypeInfo("Vim Script", Color(0xFF019833)),

        // Shaders, GPU & Hardware Description
        "glsl" to FileTypeInfo("GLSL", Color(0xFF5686A5)),
        "vert" to FileTypeInfo("Vertex Shader", Color(0xFF5686A5)),
        "frag" to FileTypeInfo("Fragment Shader", Color(0xFF5686A5)),
        "geom" to FileTypeInfo("Geometry Shader", Color(0xFF5686A5)),
        "comp" to FileTypeInfo("Compute Shader", Color(0xFF5686A5)),
        "hlsl" to FileTypeInfo("HLSL", Color(0xFF4382A1)),
        "hlsli" to FileTypeInfo("HLSL Header", Color(0xFF4382A1)),
        "wgsl" to FileTypeInfo("WGSL", Color(0xFF4A90E2)),
        "metal" to FileTypeInfo("Metal Shading", Color(0xFF007AFF)),
        "cuda" to FileTypeInfo("CUDA", Color(0xFF76B900)),
        "cu" to FileTypeInfo("CUDA", Color(0xFF76B900)),
        "cuh" to FileTypeInfo("CUDA Header", Color(0xFF76B900)),
        "opencl" to FileTypeInfo("OpenCL", Color(0xFF0071C5)),
        "verilog" to FileTypeInfo("Verilog", Color(0xFF008080)),
        "sv" to FileTypeInfo("SystemVerilog", Color(0xFF008080)),
        "svh" to FileTypeInfo("SystemVerilog Header", Color(0xFF008080)),
        "systemverilog" to FileTypeInfo("SystemVerilog", Color(0xFF008080)),
        "vhd" to FileTypeInfo("VHDL", Color(0xFF543978)),
        "vhdl" to FileTypeInfo("VHDL", Color(0xFF543978)),
        "bsv" to FileTypeInfo("Bluespec", Color(0xFF2980B9)),
        "chisel" to FileTypeInfo("Chisel", Color(0xFFD32F2F)),
        "spice" to FileTypeInfo("SPICE", Color(0xFF800080)),
        "cir" to FileTypeInfo("SPICE Circuit", Color(0xFF800080)),
        "gcode" to FileTypeInfo("G-Code", Color(0xFF5C6BC0)),

        // Smart Contracts & Web3
        "sol" to FileTypeInfo("Solidity", Color(0xFFAA6746)),
        "solidity" to FileTypeInfo("Solidity", Color(0xFFAA6746)),
        "vy" to FileTypeInfo("Vyper", Color(0xFF2980B9)),
        "vyper" to FileTypeInfo("Vyper", Color(0xFF2980B9)),
        "cairo" to FileTypeInfo("Cairo", Color(0xFFE84142)),
        "move" to FileTypeInfo("Move", Color(0xFFFF5722)),
        "clar" to FileTypeInfo("Clarity", Color(0xFF5546FF)),
        "clarity" to FileTypeInfo("Clarity", Color(0xFF5546FF)),
        "yul" to FileTypeInfo("Yul", Color(0xFF7B1FA2)),
        "cdc" to FileTypeInfo("Cadence", Color(0xFF00EF8B)),
        "cadence" to FileTypeInfo("Cadence", Color(0xFF00EF8B)),
        "fc" to FileTypeInfo("FunC", Color(0xFF0088CC)),
        "func" to FileTypeInfo("FunC", Color(0xFF0088CC)),
        "tact" to FileTypeInfo("Tact", Color(0xFF0098EA)),

        // Data, Query & Database
        "sql" to FileTypeInfo("SQL", Color(0xFFE38C00)),
        "mysql" to FileTypeInfo("MySQL", Color(0xFF4479A1)),
        "pgsql" to FileTypeInfo("PostgreSQL", Color(0xFF336791)),
        "postgres" to FileTypeInfo("PostgreSQL", Color(0xFF336791)),
        "postgresql" to FileTypeInfo("PostgreSQL", Color(0xFF336791)),
        "sqlite" to FileTypeInfo("SQLite", Color(0xFF003B57)),
        "sqlite3" to FileTypeInfo("SQLite", Color(0xFF003B57)),
        "tsql" to FileTypeInfo("T-SQL", Color(0xFFCC292B)),
        "plsql" to FileTypeInfo("PL/SQL", Color(0xFFDADADA)),
        "redis" to FileTypeInfo("Redis", Color(0xFFD82C20)),
        "mongo" to FileTypeInfo("MongoDB", Color(0xFF13AA52)),
        "mongodb" to FileTypeInfo("MongoDB", Color(0xFF13AA52)),
        "graphql" to FileTypeInfo("GraphQL", Color(0xFFE10098)),
        "gql" to FileTypeInfo("GraphQL", Color(0xFFE10098)),
        "sparql" to FileTypeInfo("SPARQL", Color(0xFF0C479D)),
        "rq" to FileTypeInfo("SPARQL", Color(0xFF0C479D)),
        "cypher" to FileTypeInfo("Cypher", Color(0xFF018BFF)),
        "cql" to FileTypeInfo("Cypher", Color(0xFF018BFF)),
        "prisma" to FileTypeInfo("Prisma", Color(0xFF2D3748)),
        "promql" to FileTypeInfo("PromQL", Color(0xFFE6522C)),
        "logql" to FileTypeInfo("LogQL", Color(0xFFF46800)),
        "kql" to FileTypeInfo("Kusto (KQL)", Color(0xFF0078D4)),
        "kusto" to FileTypeInfo("Kusto", Color(0xFF0078D4)),
        "surql" to FileTypeInfo("SurrealQL", Color(0xFFFF00A0)),
        "edgeql" to FileTypeInfo("EdgeQL", Color(0xFF00C853)),

        // Config, Serialization & Declarative Formats
        "json" to FileTypeInfo("JSON", Color(0xFFCBCB41)),
        "jsonc" to FileTypeInfo("JSON with Comments", Color(0xFFCBCB41)),
        "json5" to FileTypeInfo("JSON5", Color(0xFFCBCB41)),
        "yaml" to FileTypeInfo("YAML", Color(0xFFCB171E)),
        "yml" to FileTypeInfo("YAML", Color(0xFFCB171E)),
        "toml" to FileTypeInfo("TOML", Color(0xFF9C4121)),
        "xml" to FileTypeInfo("XML", Color(0xFFE37933)),
        "xsd" to FileTypeInfo("XML Schema", Color(0xFFE37933)),
        "xsl" to FileTypeInfo("XSLT", Color(0xFFE37933)),
        "xslt" to FileTypeInfo("XSLT", Color(0xFFE37933)),
        "ini" to FileTypeInfo("INI", Color(0xFF6D8086)),
        "cfg" to FileTypeInfo("Config", Color(0xFF6D8086)),
        "conf" to FileTypeInfo("Config", Color(0xFF6D8086)),
        "env" to FileTypeInfo("ENV", Color(0xFFECD53F)),
        "csv" to FileTypeInfo("CSV", Color(0xFF1D6F42)),
        "tsv" to FileTypeInfo("TSV", Color(0xFF1D6F42)),
        "kdl" to FileTypeInfo("KDL", Color(0xFF5E81AC)),
        "hocon" to FileTypeInfo("HOCON", Color(0xFF8F4E8B)),
        "ron" to FileTypeInfo("RON", Color(0xFF8250DF)),
        "dhall" to FileTypeInfo("Dhall", Color(0xFF00B4B6)),
        "cue" to FileTypeInfo("CUE", Color(0xFF00ADD8)),
        "jsonnet" to FileTypeInfo("Jsonnet", Color(0xFF006494)),
        "libsonnet" to FileTypeInfo("Jsonnet Lib", Color(0xFF006494)),
        "hcl" to FileTypeInfo("HCL", Color(0xFF844FBA)),
        "tf" to FileTypeInfo("Terraform", Color(0xFF844FBA)),
        "tfvars" to FileTypeInfo("Terraform Vars", Color(0xFF844FBA)),
        "terraform" to FileTypeInfo("Terraform", Color(0xFF844FBA)),
        "bicep" to FileTypeInfo("Bicep", Color(0xFF0078D4)),
        "nix" to FileTypeInfo("Nix", Color(0xFF5277C3)),
        "properties" to FileTypeInfo("Properties", Color(0xFF2D3748)),

        // DevOps & Build Tooling
        "docker" to FileTypeInfo("Docker", Color(0xFF2496ED), "🐳"),
        "dockerfile" to FileTypeInfo("Dockerfile", Color(0xFF2496ED), "🐳"),
        "cmake" to FileTypeInfo("CMake", Color(0xFF064F8C)),
        "meson" to FileTypeInfo("Meson", Color(0xFF008B8B)),
        "ninja" to FileTypeInfo("Ninja", Color(0xFF555555)),
        "starlark" to FileTypeInfo("Starlark", Color(0xFF43A047)),
        "bzl" to FileTypeInfo("Bazel Starlark", Color(0xFF43A047)),
        "bazel" to FileTypeInfo("Bazel", Color(0xFF43A047)),
        "just" to FileTypeInfo("Justfile", Color(0xFF6C757D)),
        "justfile" to FileTypeInfo("Justfile", Color(0xFF6C757D)),
        "earthfile" to FileTypeInfo("Earthly", Color(0xFF30B77D)),
        "earthly" to FileTypeInfo("Earthly", Color(0xFF30B77D)),
        "taskfile" to FileTypeInfo("Taskfile", Color(0xFF2B5797)),
        "vagrant" to FileTypeInfo("Vagrantfile", Color(0xFF1563FF)),
        "procfile" to FileTypeInfo("Procfile", Color(0xFF673AB7)),
        "bb" to FileTypeInfo("BitBake", Color(0xFF2E3440)),
        "bbappend" to FileTypeInfo("BitBake Append", Color(0xFF2E3440)),

        // Networking, RPC & Protocols
        "proto" to FileTypeInfo("Protobuf", Color(0xFF4F5D95)),
        "protobuf" to FileTypeInfo("Protobuf", Color(0xFF4F5D95)),
        "capnp" to FileTypeInfo("Cap'n Proto", Color(0xFF26A69A)),
        "fbs" to FileTypeInfo("FlatBuffers", Color(0xFF4DB6AC)),
        "flatbuffers" to FileTypeInfo("FlatBuffers", Color(0xFF4DB6AC)),
        "thrift" to FileTypeInfo("Apache Thrift", Color(0xFFF44336)),
        "avro" to FileTypeInfo("Apache Avro", Color(0xFF00897B)),
        "avsc" to FileTypeInfo("Avro Schema", Color(0xFF00897B)),
        "asn" to FileTypeInfo("ASN.1", Color(0xFF78909C)),
        "asn1" to FileTypeInfo("ASN.1", Color(0xFF78909C)),
        "http" to FileTypeInfo("HTTP Request", Color(0xFF026E00)),
        "rest" to FileTypeInfo("REST Client", Color(0xFF026E00)),
        "openapi" to FileTypeInfo("OpenAPI", Color(0xFF85EA2D)),
        "swagger" to FileTypeInfo("Swagger", Color(0xFF85EA2D)),
        "asyncapi" to FileTypeInfo("AsyncAPI", Color(0xFF0885FF)),
        "nginx" to FileTypeInfo("Nginx", Color(0xFF009639)),
        "apache" to FileTypeInfo("Apache", Color(0xFFD22128)),
        "caddy" to FileTypeInfo("Caddyfile", Color(0xFF22B24C)),
        "caddyfile" to FileTypeInfo("Caddyfile", Color(0xFF22B24C)),
        "haproxy" to FileTypeInfo("HAProxy", Color(0xFF11557C)),

        // Documentation, Scientific & Markup
        "md" to FileTypeInfo("Markdown", Color(0xFF4A90E2)),
        "markdown" to FileTypeInfo("Markdown", Color(0xFF4A90E2)),
        "tex" to FileTypeInfo("LaTeX", Color(0xFF3D6117)),
        "latex" to FileTypeInfo("LaTeX", Color(0xFF3D6117)),
        "tex-raw" to FileTypeInfo("LaTeX", Color(0xFF3D6117)),
        "math" to FileTypeInfo("Math", Color(0xFF3D6117)),
        "katex" to FileTypeInfo("KaTeX", Color(0xFF3D6117)),
        "bib" to FileTypeInfo("BibTeX", Color(0xFF795548)),
        "bibtex" to FileTypeInfo("BibTeX", Color(0xFF795548)),
        "typ" to FileTypeInfo("Typst", Color(0xFF239DAD)),
        "typst" to FileTypeInfo("Typst", Color(0xFF239DAD)),
        "adoc" to FileTypeInfo("AsciiDoc", Color(0xFFE40046)),
        "asciidoc" to FileTypeInfo("AsciiDoc", Color(0xFFE40046)),
        "org" to FileTypeInfo("Org-mode", Color(0xFF77AA99)),
        "rst" to FileTypeInfo("reStructuredText", Color(0xFF1480C0)),
        "restructuredtext" to FileTypeInfo("reStructuredText", Color(0xFF1480C0)),
        "textile" to FileTypeInfo("Textile", Color(0xFF607D8B)),
        "mermaid" to FileTypeInfo("Mermaid", Color(0xFFFF3670)),
        "puml" to FileTypeInfo("PlantUML", Color(0xFFF57C00)),
        "plantuml" to FileTypeInfo("PlantUML", Color(0xFFF57C00)),
        "dot" to FileTypeInfo("Graphviz (DOT)", Color(0xFF30638E)),
        "gv" to FileTypeInfo("Graphviz", Color(0xFF30638E)),

        // Assembly, WebAssembly & Low-Level
        "asm" to FileTypeInfo("Assembly", Color(0xFF6E4C13)),
        "s" to FileTypeInfo("Assembly", Color(0xFF6E4C13)),
        "assembly" to FileTypeInfo("Assembly", Color(0xFF6E4C13)),
        "nasm" to FileTypeInfo("NASM", Color(0xFF6E4C13)),
        "wasm" to FileTypeInfo("WebAssembly", Color(0xFF654FF0)),
        "wat" to FileTypeInfo("WAT", Color(0xFF654FF0)),

        // Diff, Formats, Regex & Grammars
        "diff" to FileTypeInfo("Diff", Color(0xFF888888)),
        "patch" to FileTypeInfo("Patch", Color(0xFF888888)),
        "txt" to FileTypeInfo("Text", Color(0xFF888888)),
        "log" to FileTypeInfo("Log", Color(0xFF888888)),
        "svg" to FileTypeInfo("SVG", Color(0xFFFFB13B)),
        "regex" to FileTypeInfo("RegEx", Color(0xFF009688)),
        "regexp" to FileTypeInfo("RegEx", Color(0xFF009688)),
        "bnf" to FileTypeInfo("BNF", Color(0xFF607D8B)),
        "ebnf" to FileTypeInfo("EBNF", Color(0xFF607D8B)),
        "g4" to FileTypeInfo("ANTLR", Color(0xFFC0392B)),
        "antlr" to FileTypeInfo("ANTLR", Color(0xFFC0392B)),
        "y" to FileTypeInfo("Yacc", Color(0xFF4B6EAF)),
        "yacc" to FileTypeInfo("Yacc", Color(0xFF4B6EAF)),
        "bison" to FileTypeInfo("Bison", Color(0xFF4B6EAF)),
        "l" to FileTypeInfo("Flex", Color(0xFF5C6BC0)),
        "flex" to FileTypeInfo("Flex", Color(0xFF5C6BC0)),
        "lex" to FileTypeInfo("Lex", Color(0xFF5C6BC0)),

        // Documents & CAD Drawings
        "pdf" to FileTypeInfo("PDF", Color(0xFFF40F02)),
        "docx" to FileTypeInfo("Word", Color(0xFF185ABD)),
        "doc" to FileTypeInfo("Word", Color(0xFF185ABD)),
        "xlsx" to FileTypeInfo("Excel", Color(0xFF1D6F42)),
        "xls" to FileTypeInfo("Excel", Color(0xFF1D6F42)),
        "pptx" to FileTypeInfo("PowerPoint", Color(0xFFD24726)),
        "ppt" to FileTypeInfo("PowerPoint", Color(0xFFD24726)),
        "key" to FileTypeInfo("Keynote", Color(0xFF007AFF)),
        "dwg" to FileTypeInfo("AutoCAD DWG", Color(0xFF0284C7)),
        "dxf" to FileTypeInfo("AutoCAD DXF", Color(0xFF0D9488)),
        "zip" to FileTypeInfo("ZIP", Color(0xFFD97706)),
        "rar" to FileTypeInfo("RAR", Color(0xFFD97706)),
        "7z" to FileTypeInfo("7-Zip", Color(0xFFD97706)),
        "tar" to FileTypeInfo("TAR", Color(0xFFD97706)),
        "gz" to FileTypeInfo("GZIP", Color(0xFFD97706)),
        "tgz" to FileTypeInfo("TAR.GZ", Color(0xFFD97706)),
        "bz2" to FileTypeInfo("BZIP2", Color(0xFFD97706)),
        "xz" to FileTypeInfo("XZ", Color(0xFFD97706)),
        "zst" to FileTypeInfo("ZSTD", Color(0xFFD97706)),
        "lz4" to FileTypeInfo("LZ4", Color(0xFFD97706)),
        "cab" to FileTypeInfo("CAB", Color(0xFFD97706)),
        "apk" to FileTypeInfo("Android APK", Color(0xFF16A34A)),
        "xapk" to FileTypeInfo("Android XAPK", Color(0xFF16A34A)),
        "apks" to FileTypeInfo("Android APKS", Color(0xFF16A34A)),
        "apkm" to FileTypeInfo("Android APKM", Color(0xFF16A34A)),
        "aab" to FileTypeInfo("Android Bundle", Color(0xFF16A34A)),
        "ipa" to FileTypeInfo("iOS IPA", Color(0xFF2563EB)),
        "dmg" to FileTypeInfo("macOS DMG", Color(0xFF475569)),
        "pkg" to FileTypeInfo("macOS PKG", Color(0xFF475569)),
        "exe" to FileTypeInfo("Windows EXE", Color(0xFF0369A1)),
        "msi" to FileTypeInfo("Windows MSI", Color(0xFF0369A1)),
        "deb" to FileTypeInfo("Debian DEB", Color(0xFFEA580C)),
        "rpm" to FileTypeInfo("RPM Package", Color(0xFFEA580C)),
        "appimage" to FileTypeInfo("AppImage", Color(0xFFEA580C)),
        "iso" to FileTypeInfo("ISO Image", Color(0xFF334155)),
        "img" to FileTypeInfo("Disk Image", Color(0xFF334155)),
        "war" to FileTypeInfo("Java WAR", Color(0xFFC2410C)),
        "vsix" to FileTypeInfo("VS Code Extension", Color(0xFF3B82F6)),
        "crx" to FileTypeInfo("Chrome Extension", Color(0xFF3B82F6)),
        "xpi" to FileTypeInfo("Firefox Extension", Color(0xFF3B82F6)),
        "epub" to FileTypeInfo("EPUB", Color(0xFF0F766E)),
        "mobi" to FileTypeInfo("MOBI", Color(0xFF0F766E)),
        "azw3" to FileTypeInfo("AZW3", Color(0xFF0F766E)),
        "cer" to FileTypeInfo("Certificate", Color(0xFF059669)),
        "crt" to FileTypeInfo("Certificate", Color(0xFF059669)),
        "pcap" to FileTypeInfo("PCAP", Color(0xFF0891B2)),
        "pcapng" to FileTypeInfo("PCAPNG", Color(0xFF0891B2)),
        "har" to FileTypeInfo("HAR", Color(0xFF0891B2)),
        "parquet" to FileTypeInfo("Parquet", Color(0xFF4338CA)),
        "db" to FileTypeInfo("Database", Color(0xFF4F46E5)),
        "duckdb" to FileTypeInfo("DuckDB", Color(0xFF4F46E5)),
        "fig" to FileTypeInfo("Figma", Color(0xFF6366F1)),
        "sketch" to FileTypeInfo("Sketch", Color(0xFF6366F1)),
        "psd" to FileTypeInfo("Photoshop", Color(0xFF6366F1)),
        "ai" to FileTypeInfo("Illustrator", Color(0xFF6366F1)),
        "stl" to FileTypeInfo("STL 3D", Color(0xFF06B6D4)),
        "step" to FileTypeInfo("STEP 3D", Color(0xFF06B6D4)),
        "stp" to FileTypeInfo("STEP 3D", Color(0xFF06B6D4)),
        "obj" to FileTypeInfo("OBJ 3D", Color(0xFF06B6D4)),
        "glb" to FileTypeInfo("GLB 3D", Color(0xFF06B6D4)),
        "gltf" to FileTypeInfo("glTF 3D", Color(0xFF06B6D4)),
        "fbx" to FileTypeInfo("FBX 3D", Color(0xFF06B6D4)),
        "blend" to FileTypeInfo("Blender", Color(0xFF06B6D4)),
        "3mf" to FileTypeInfo("3MF 3D", Color(0xFF06B6D4)),
        "usdz" to FileTypeInfo("USDZ 3D", Color(0xFF06B6D4)),
        "woff2" to FileTypeInfo("WOFF2 Font", Color(0xFF64748B)),
        "woff" to FileTypeInfo("WOFF Font", Color(0xFF64748B)),
        "ttf" to FileTypeInfo("TrueType Font", Color(0xFF64748B)),
        "otf" to FileTypeInfo("OpenType Font", Color(0xFF64748B))
    )

    private val fileNames: Map<String, String> = mapOf(
        ".angular-cli.json" to "file_icon_angular",
        ".babelrc" to "file_icon_babel",
        ".babelrc.cjs" to "file_icon_babel",
        ".babelrc.cts" to "file_icon_babel",
        ".babelrc.js" to "file_icon_babel",
        ".babelrc.json" to "file_icon_babel",
        ".babelrc.mjs" to "file_icon_babel",
        ".d.ts" to "file_icon_dts",
        ".direnv" to "file_icon_gear",
        ".editorconfig" to "file_icon_editorconfig",
        ".env" to "file_icon_gear",
        ".env.dev" to "file_icon_gear",
        ".env.development" to "file_icon_gear",
        ".env.local" to "file_icon_gear",
        ".env.prod" to "file_icon_gear",
        ".env.production" to "file_icon_gear",
        ".env.test" to "file_icon_gear",
        ".eslintcache" to "file_icon_eslint",
        ".eslintignore" to "file_icon_eslint",
        ".eslintrc" to "file_icon_eslint",
        ".eslintrc-jsdoc.js" to "file_icon_eslint",
        ".eslintrc-md.js" to "file_icon_eslint",
        ".eslintrc.cjs" to "file_icon_eslint",
        ".eslintrc.js" to "file_icon_eslint",
        ".eslintrc.json" to "file_icon_eslint",
        ".eslintrc.yaml" to "file_icon_eslint",
        ".eslintrc.yml" to "file_icon_eslint",
        ".esmrc" to "file_icon_node",
        ".feature" to "file_icon_cucumber",
        ".firebaserc" to "file_icon_firebase",
        ".git-blame-ignore" to "file_icon_git",
        ".gitattributes" to "file_icon_git",
        ".gitconfig" to "file_icon_git",
        ".github" to "file_icon_github",
        ".gitignore" to "file_icon_git",
        ".gitignore-global" to "file_icon_git",
        ".gitignore_global" to "file_icon_git",
        ".gitinclude" to "file_icon_git",
        ".gitkeep" to "file_icon_git",
        ".gitlab-ci.yml" to "file_icon_gitlab",
        ".gitmodules" to "file_icon_git",
        ".graphqlconfig" to "file_icon_graphql",
        ".graphqlrc" to "file_icon_graphql",
        ".graphqlrc.cjs" to "file_icon_graphql",
        ".graphqlrc.js" to "file_icon_graphql",
        ".graphqlrc.json" to "file_icon_graphql",
        ".graphqlrc.toml" to "file_icon_graphql",
        ".graphqlrc.ts" to "file_icon_graphql",
        ".graphqlrc.yaml" to "file_icon_graphql",
        ".graphqlrc.yml" to "file_icon_graphql",
        ".hugo_build.lock" to "file_icon_hugo",
        ".io-config.json" to "file_icon_ionic",
        ".jestrc" to "file_icon_jest",
        ".jestrc.js" to "file_icon_jest",
        ".jestrc.json" to "file_icon_jest",
        ".luacheckrc" to "file_icon_lua",
        ".mcattributes" to "file_icon_minecraft",
        ".mcdefinitions" to "file_icon_minecraft",
        ".mcignore" to "file_icon_minecraft",
        ".nest-cli.json" to "file_icon_nest",
        ".nestconfig.json" to "file_icon_nest",
        ".node-version" to "file_icon_node",
        ".nowignore" to "file_icon_vercel",
        ".npmignore" to "file_icon_npm",
        ".npmrc" to "file_icon_npm",
        ".nuxtignore" to "file_icon_nuxt",
        ".nuxtrc" to "file_icon_nuxt",
        ".nvmrc" to "file_icon_node",
        ".oxlintignore" to "file_icon_oxlint",
        ".oxlintrc.json" to "file_icon_oxlint",
        ".perl" to "file_icon_perl",
        ".pnpmfile.cjs" to "file_icon_pnpm",
        ".postcssrc" to "file_icon_postcss",
        ".postcssrc.cjs" to "file_icon_postcss",
        ".postcssrc.cts" to "file_icon_postcss",
        ".postcssrc.js" to "file_icon_postcss",
        ".postcssrc.json" to "file_icon_postcss",
        ".postcssrc.ts" to "file_icon_postcss",
        ".postcssrc.yaml" to "file_icon_postcss",
        ".postcssrc.yml" to "file_icon_postcss",
        ".prettierignore" to "file_icon_prettier",
        ".prettierrc" to "file_icon_prettier",
        ".prettierrc.cjs" to "file_icon_prettier",
        ".prettierrc.js" to "file_icon_prettier",
        ".prettierrc.json" to "file_icon_prettier",
        ".prettierrc.json5" to "file_icon_prettier",
        ".prettierrc.mjs" to "file_icon_prettier",
        ".prettierrc.toml" to "file_icon_prettier",
        ".prettierrc.yaml" to "file_icon_prettier",
        ".prettierrc.yml" to "file_icon_prettier",
        ".pubignore" to "file_icon_dart",
        ".pug-lintrc" to "file_icon_pug",
        ".pug-lintrc.js" to "file_icon_pug",
        ".pug-lintrc.json" to "file_icon_pug",
        ".pylintrc" to "file_icon_python",
        ".python-version" to "file_icon_python",
        ".rhistory" to "file_icon_r",
        ".styl" to "file_icon_stylus",
        ".stylelintcache" to "file_icon_stylelint",
        ".stylelintignore" to "file_icon_stylelint",
        ".stylelintrc" to "file_icon_stylelint",
        ".stylelintrc.cjs" to "file_icon_stylelint",
        ".stylelintrc.js" to "file_icon_stylelint",
        ".stylelintrc.json" to "file_icon_stylelint",
        ".stylelintrc.yaml" to "file_icon_stylelint",
        ".stylelintrc.yml" to "file_icon_stylelint",
        ".swcrc" to "file_icon_swc",
        ".vercel" to "file_icon_vercel",
        ".vercelignore" to "file_icon_vercel",
        ".vscodeignore" to "file_icon_ignore",
        "angular-cli.json" to "file_icon_angular",
        "angular.json" to "file_icon_angular",
        "astro.config.cjs" to "file_icon_astro",
        "astro.config.cts" to "file_icon_astro",
        "astro.config.js" to "file_icon_astro",
        "astro.config.mjs" to "file_icon_astro",
        "astro.config.mts" to "file_icon_astro",
        "astro.config.ts" to "file_icon_astro",
        "babel.config.cjs" to "file_icon_babel",
        "babel.config.cts" to "file_icon_babel",
        "babel.config.js" to "file_icon_babel",
        "babel.config.json" to "file_icon_babel",
        "babel.config.mjs" to "file_icon_babel",
        "babel.config.ts" to "file_icon_babel",
        "biome.json" to "file_icon_biome",
        "biome.jsonc" to "file_icon_biome",
        "bruno.json" to "file_icon_bruno",
        "build" to "file_icon_starlark",
        "bun.lockb" to "file_icon_bun",
        "bunfig.toml" to "file_icon_bun",
        "capacitor.config.json" to "file_icon_capacitor",
        "capacitor.config.ts" to "file_icon_capacitor",
        "cmakecache.txt" to "file_icon_cmake",
        "cmakelists.txt" to "file_icon_cmake",
        "commit-msg" to "file_icon_shell",
        "compose.alpha.yaml" to "file_icon_docker",
        "compose.alpha.yml" to "file_icon_docker",
        "compose.beta.yaml" to "file_icon_docker",
        "compose.beta.yml" to "file_icon_docker",
        "compose.ci.yaml" to "file_icon_docker",
        "compose.ci.yml" to "file_icon_docker",
        "compose.dev.yaml" to "file_icon_docker",
        "compose.dev.yml" to "file_icon_docker",
        "compose.development.yaml" to "file_icon_docker",
        "compose.development.yml" to "file_icon_docker",
        "compose.local.yaml" to "file_icon_docker",
        "compose.local.yml" to "file_icon_docker",
        "compose.override.yaml" to "file_icon_docker",
        "compose.override.yml" to "file_icon_docker",
        "compose.prod.yaml" to "file_icon_docker",
        "compose.prod.yml" to "file_icon_docker",
        "compose.production.yaml" to "file_icon_docker",
        "compose.production.yml" to "file_icon_docker",
        "compose.stage.yaml" to "file_icon_docker",
        "compose.stage.yml" to "file_icon_docker",
        "compose.staging.yaml" to "file_icon_docker",
        "compose.staging.yml" to "file_icon_docker",
        "compose.test.yaml" to "file_icon_docker",
        "compose.test.yml" to "file_icon_docker",
        "compose.testing.yaml" to "file_icon_docker",
        "compose.testing.yml" to "file_icon_docker",
        "compose.web.yaml" to "file_icon_docker",
        "compose.web.yml" to "file_icon_docker",
        "compose.worker.yaml" to "file_icon_docker",
        "compose.worker.yml" to "file_icon_docker",
        "compose.yaml" to "file_icon_docker",
        "compose.yml" to "file_icon_docker",
        "contentlayer.config.js" to "file_icon_contentlayer",
        "contentlayer.config.ts" to "file_icon_contentlayer",
        "css.ts" to "file_icon_vanilla_extract",
        "cypress.config.cjs" to "file_icon_cypress",
        "cypress.config.js" to "file_icon_cypress",
        "cypress.config.mjs" to "file_icon_cypress",
        "cypress.config.ts" to "file_icon_cypress",
        "cypress.env.json" to "file_icon_cypress",
        "cypress.json" to "file_icon_cypress",
        "deno.json" to "file_icon_deno",
        "deno.jsonc" to "file_icon_deno",
        "dev.vars" to "file_icon_cloudflare_workers",
        "docker-compose.alpha.yaml" to "file_icon_docker",
        "docker-compose.alpha.yml" to "file_icon_docker",
        "docker-compose.beta.yaml" to "file_icon_docker",
        "docker-compose.beta.yml" to "file_icon_docker",
        "docker-compose.ci.yaml" to "file_icon_docker",
        "docker-compose.ci.yml" to "file_icon_docker",
        "docker-compose.dev.yaml" to "file_icon_docker",
        "docker-compose.dev.yml" to "file_icon_docker",
        "docker-compose.development.yaml" to "file_icon_docker",
        "docker-compose.development.yml" to "file_icon_docker",
        "docker-compose.local.yaml" to "file_icon_docker",
        "docker-compose.local.yml" to "file_icon_docker",
        "docker-compose.override.yaml" to "file_icon_docker",
        "docker-compose.override.yml" to "file_icon_docker",
        "docker-compose.prod.yaml" to "file_icon_docker",
        "docker-compose.prod.yml" to "file_icon_docker",
        "docker-compose.production.yaml" to "file_icon_docker",
        "docker-compose.production.yml" to "file_icon_docker",
        "docker-compose.stage.yaml" to "file_icon_docker",
        "docker-compose.stage.yml" to "file_icon_docker",
        "docker-compose.staging.yaml" to "file_icon_docker",
        "docker-compose.staging.yml" to "file_icon_docker",
        "docker-compose.test.yaml" to "file_icon_docker",
        "docker-compose.test.yml" to "file_icon_docker",
        "docker-compose.testing.yaml" to "file_icon_docker",
        "docker-compose.testing.yml" to "file_icon_docker",
        "docker-compose.web.yaml" to "file_icon_docker",
        "docker-compose.web.yml" to "file_icon_docker",
        "docker-compose.worker.yaml" to "file_icon_docker",
        "docker-compose.worker.yml" to "file_icon_docker",
        "docker-compose.yaml" to "file_icon_docker",
        "docker-compose.yml" to "file_icon_docker",
        "dockerfile" to "file_icon_docker",
        "dockerfile.alpha" to "file_icon_docker",
        "dockerfile.beta" to "file_icon_docker",
        "dockerfile.ci" to "file_icon_docker",
        "dockerfile.dev" to "file_icon_docker",
        "dockerfile.development" to "file_icon_docker",
        "dockerfile.local" to "file_icon_docker",
        "dockerfile.prod" to "file_icon_docker",
        "dockerfile.production" to "file_icon_docker",
        "dockerfile.stage" to "file_icon_docker",
        "dockerfile.staging" to "file_icon_docker",
        "dockerfile.test" to "file_icon_docker",
        "dockerfile.testing" to "file_icon_docker",
        "dockerfile.web" to "file_icon_docker",
        "dockerfile.worker" to "file_icon_docker",
        "docusaurus.config.js" to "file_icon_docusaurus",
        "docusaurus.config.ts" to "file_icon_docusaurus",
        "drizzle.config.ts" to "file_icon_drizzle",
        "dune" to "file_icon_dune",
        "dune-project" to "file_icon_dune",
        "dune-workspace" to "file_icon_dune",
        "dune-workspace.dev" to "file_icon_dune",
        "ec.config.mjs" to "file_icon_expressive_code",
        "eslint.config.cjs" to "file_icon_eslint",
        "eslint.config.js" to "file_icon_eslint",
        "eslint.config.mjs" to "file_icon_eslint",
        "file.config" to "file_icon_gear",
        "firebase.json" to "file_icon_firebase",
        "firestore.indexes.json" to "file_icon_firebase",
        "firestore.rules" to "file_icon_firebase",
        "fresh.config.js" to "file_icon_fresh",
        "fresh.config.mjs" to "file_icon_fresh",
        "fresh.config.mts" to "file_icon_fresh",
        "fresh.config.ts" to "file_icon_fresh",
        "gatsby-browser.js" to "file_icon_gatsby",
        "gatsby-browser.tsx" to "file_icon_gatsby",
        "gatsby-config.js" to "file_icon_gatsby",
        "gatsby-config.mjs" to "file_icon_gatsby",
        "gatsby-config.ts" to "file_icon_gatsby",
        "gatsby-node.js" to "file_icon_gatsby",
        "gatsby-node.mjs" to "file_icon_gatsby",
        "gatsby-node.ts" to "file_icon_gatsby",
        "gatsby-ssr.js" to "file_icon_gatsby",
        "gatsby-ssr.tsx" to "file_icon_gatsby",
        "git-history" to "file_icon_git",
        "github" to "file_icon_github",
        "github-issues" to "file_icon_github",
        "gitlab-ci.yml" to "file_icon_gitlab",
        "go.mod" to "file_icon_go_mod",
        "go.sum" to "file_icon_go_mod",
        "go.work" to "file_icon_go_mod",
        "go.work.sum" to "file_icon_go_mod",
        "gradle-wrapper.properties" to "file_icon_gradle",
        "gradle.properties" to "file_icon_gradle",
        "gradlew" to "file_icon_gradle",
        "graphql.config.js" to "file_icon_graphql",
        "graphql.config.json" to "file_icon_graphql",
        "graphql.config.toml" to "file_icon_graphql",
        "graphql.config.ts" to "file_icon_graphql",
        "graphql.config.yaml" to "file_icon_graphql",
        "graphql.config.yml" to "file_icon_graphql",
        "gulp.config.json" to "file_icon_gulp",
        "gulpfile.babel.js" to "file_icon_gulp",
        "gulpfile.cts" to "file_icon_gulp",
        "gulpfile.js" to "file_icon_gulp",
        "gulpfile.mjs" to "file_icon_gulp",
        "gulpfile.mts" to "file_icon_gulp",
        "gulpfile.ts" to "file_icon_gulp",
        "ionic.config.json" to "file_icon_ionic",
        "jenkinsfile" to "file_icon_jenkins",
        "jest-e2e.config.cjs" to "file_icon_jest",
        "jest-e2e.config.cts" to "file_icon_jest",
        "jest-e2e.config.js" to "file_icon_jest",
        "jest-e2e.config.json" to "file_icon_jest",
        "jest-e2e.config.mjs" to "file_icon_jest",
        "jest-e2e.config.mts" to "file_icon_jest",
        "jest-e2e.config.ts" to "file_icon_jest",
        "jest-e2e.json" to "file_icon_jest",
        "jest-github-actions-reporter.js" to "file_icon_jest",
        "jest-unit.config.js" to "file_icon_jest",
        "jest.config.cjs" to "file_icon_jest",
        "jest.config.cts" to "file_icon_jest",
        "jest.config.js" to "file_icon_jest",
        "jest.config.json" to "file_icon_jest",
        "jest.config.mjs" to "file_icon_jest",
        "jest.config.mts" to "file_icon_jest",
        "jest.config.ts" to "file_icon_jest",
        "jest.e2e.config.cjs" to "file_icon_jest",
        "jest.e2e.config.cts" to "file_icon_jest",
        "jest.e2e.config.js" to "file_icon_jest",
        "jest.e2e.config.json" to "file_icon_jest",
        "jest.e2e.config.mjs" to "file_icon_jest",
        "jest.e2e.config.mts" to "file_icon_jest",
        "jest.e2e.config.ts" to "file_icon_jest",
        "jest.e2e.json" to "file_icon_jest",
        "jest.json" to "file_icon_jest",
        "jest.setup.js" to "file_icon_jest",
        "jest.setup.ts" to "file_icon_jest",
        "jest.teardown.js" to "file_icon_jest",
        "keystatic.config.ts" to "file_icon_keystatic",
        "keystatic.page.ts" to "file_icon_keystatic",
        "knip.json" to "file_icon_knip",
        "knip.jsonc" to "file_icon_knip",
        "knip.ts" to "file_icon_knip",
        "license" to "file_icon_license",
        "license-agpl" to "file_icon_license",
        "license-apache" to "file_icon_license",
        "license-bsd" to "file_icon_license",
        "license-gpl" to "file_icon_license",
        "license-lgpl" to "file_icon_license",
        "license-mit" to "file_icon_license",
        "license.md" to "file_icon_license",
        "license.rst" to "file_icon_license",
        "license.txt" to "file_icon_license",
        "lunaria.config.json" to "file_icon_lunaria",
        "manifest.in" to "file_icon_python",
        "markdoc.config.ts" to "file_icon_markdoc",
        "nest-cli.json" to "file_icon_nest",
        "nestconfig.json" to "file_icon_nest",
        "netlify.json" to "file_icon_netlify",
        "netlify.toml" to "file_icon_netlify",
        "netlify.yaml" to "file_icon_netlify",
        "netlify.yml" to "file_icon_netlify",
        "next.config.js" to "file_icon_next",
        "next.config.mjs" to "file_icon_next",
        "next.config.mts" to "file_icon_next",
        "next.config.ts" to "file_icon_next",
        "nodemon-debug.json" to "file_icon_nodemon",
        "nodemon.json" to "file_icon_nodemon",
        "now.json" to "file_icon_vercel",
        "nuxt.config.js" to "file_icon_nuxt",
        "nuxt.config.mjs" to "file_icon_nuxt",
        "nuxt.config.mts" to "file_icon_nuxt",
        "nuxt.config.ts" to "file_icon_nuxt",
        "package-lock.json" to "file_icon_node",
        "package.json" to "file_icon_node",
        "panda.config.ts" to "file_icon_panda",
        "pipfile" to "file_icon_python",
        "pnpm-lock.yaml" to "file_icon_pnpm",
        "pnpm-workspace.yaml" to "file_icon_pnpm",
        "post-merge" to "file_icon_shell",
        "postcss.config.cjs" to "file_icon_postcss",
        "postcss.config.cts" to "file_icon_postcss",
        "postcss.config.js" to "file_icon_postcss",
        "postcss.config.mjs" to "file_icon_postcss",
        "postcss.config.mts" to "file_icon_postcss",
        "postcss.config.ts" to "file_icon_postcss",
        "pre-commit" to "file_icon_shell",
        "pre-push" to "file_icon_shell",
        "prettier.config.cjs" to "file_icon_prettier",
        "prettier.config.js" to "file_icon_prettier",
        "prettier.config.mjs" to "file_icon_prettier",
        "prisma.yml" to "file_icon_prisma",
        "pulumi.yaml" to "file_icon_pulumi",
        "pylintrc" to "file_icon_python",
        "pyproject.toml" to "file_icon_python",
        "requirements.txt" to "file_icon_python",
        "robots.txt" to "file_icon_text",
        "rome.json" to "file_icon_rome",
        "rsbuild.config.cjs" to "file_icon_rsbuild",
        "rsbuild.config.cts" to "file_icon_rsbuild",
        "rsbuild.config.js" to "file_icon_rsbuild",
        "rsbuild.config.mjs" to "file_icon_rsbuild",
        "rsbuild.config.mts" to "file_icon_rsbuild",
        "rsbuild.config.ts" to "file_icon_rsbuild",
        "rslib.config.cjs" to "file_icon_rslib",
        "rslib.config.cts" to "file_icon_rslib",
        "rslib.config.js" to "file_icon_rslib",
        "rslib.config.mjs" to "file_icon_rslib",
        "rslib.config.mts" to "file_icon_rslib",
        "rslib.config.ts" to "file_icon_rslib",
        "rspack.config.cjs" to "file_icon_rspack",
        "rspack.config.js" to "file_icon_rspack",
        "rspack.config.mjs" to "file_icon_rspack",
        "rspack.config.ts" to "file_icon_rspack",
        "sanity.cli.ts" to "file_icon_sanity",
        "sanity.config.ts" to "file_icon_sanity",
        "sanity.theme.mjs" to "file_icon_sanity",
        "serverless.yml" to "file_icon_severless",
        "setup.cfg" to "file_icon_python",
        "stylelint.config.cjs" to "file_icon_stylelint",
        "stylelint.config.js" to "file_icon_stylelint",
        "svelte.config.cjs" to "file_icon_svelte",
        "svelte.config.js" to "file_icon_svelte",
        "svelte.ts" to "file_icon_svelte_ts",
        "tailwind.config.cjs" to "file_icon_tailwind",
        "tailwind.config.cts" to "file_icon_tailwind",
        "tailwind.config.js" to "file_icon_tailwind",
        "tailwind.config.mts" to "file_icon_tailwind",
        "tailwind.config.ts" to "file_icon_tailwind",
        "tailwind.js" to "file_icon_tailwind",
        "tailwind.ts" to "file_icon_tailwind",
        "test.js" to "file_icon_js_test",
        "test.ts" to "file_icon_ts_test",
        "tsconfig.app.json" to "file_icon_tsconfig",
        "tsconfig.base.json" to "file_icon_tsconfig",
        "tsconfig.build.json" to "file_icon_tsconfig",
        "tsconfig.cjs.json" to "file_icon_tsconfig",
        "tsconfig.config.json" to "file_icon_tsconfig",
        "tsconfig.e2e.json" to "file_icon_tsconfig",
        "tsconfig.editor.json" to "file_icon_tsconfig",
        "tsconfig.eslint.json" to "file_icon_tsconfig",
        "tsconfig.esm.json" to "file_icon_tsconfig",
        "tsconfig.json" to "file_icon_tsconfig",
        "tsconfig.lib.json" to "file_icon_tsconfig",
        "tsconfig.mjs.json" to "file_icon_tsconfig",
        "tsconfig.node.json" to "file_icon_tsconfig",
        "tsconfig.spec.json" to "file_icon_tsconfig",
        "tsconfig.test.json" to "file_icon_ts_test",
        "tsconfig.vitest.json" to "file_icon_tsconfig",
        "tsconfig.web.json" to "file_icon_tsconfig",
        "tsconfig.webworker.json" to "file_icon_tsconfig",
        "turbo.json" to "file_icon_turborepo",
        "uno.config.js" to "file_icon_unocss",
        "uno.config.mjs" to "file_icon_unocss",
        "uno.config.mts" to "file_icon_unocss",
        "uno.config.ts" to "file_icon_unocss",
        "unocss.config.js" to "file_icon_unocss",
        "unocss.config.mjs" to "file_icon_unocss",
        "unocss.config.mts" to "file_icon_unocss",
        "unocss.config.ts" to "file_icon_unocss",
        "vercel.json" to "file_icon_vercel",
        "vite.base.config.cjs" to "file_icon_vite",
        "vite.base.config.cts" to "file_icon_vite",
        "vite.base.config.js" to "file_icon_vite",
        "vite.base.config.mjs" to "file_icon_vite",
        "vite.base.config.mts" to "file_icon_vite",
        "vite.base.config.ts" to "file_icon_vite",
        "vite.config.cjs" to "file_icon_vite",
        "vite.config.cts" to "file_icon_vite",
        "vite.config.electron.cjs" to "file_icon_vite",
        "vite.config.electron.cts" to "file_icon_vite",
        "vite.config.electron.js" to "file_icon_vite",
        "vite.config.electron.mjs" to "file_icon_vite",
        "vite.config.electron.mts" to "file_icon_vite",
        "vite.config.electron.ts" to "file_icon_vite",
        "vite.config.js" to "file_icon_vite",
        "vite.config.mjs" to "file_icon_vite",
        "vite.config.mts" to "file_icon_vite",
        "vite.config.ts" to "file_icon_vite",
        "vite.main.config.cjs" to "file_icon_vite",
        "vite.main.config.cts" to "file_icon_vite",
        "vite.main.config.js" to "file_icon_vite",
        "vite.main.config.mjs" to "file_icon_vite",
        "vite.main.config.mts" to "file_icon_vite",
        "vite.main.config.ts" to "file_icon_vite",
        "vite.preload.config.cjs" to "file_icon_vite",
        "vite.preload.config.cts" to "file_icon_vite",
        "vite.preload.config.js" to "file_icon_vite",
        "vite.preload.config.mjs" to "file_icon_vite",
        "vite.preload.config.mts" to "file_icon_vite",
        "vite.preload.config.ts" to "file_icon_vite",
        "vite.renderer.config.cjs" to "file_icon_vite",
        "vite.renderer.config.cts" to "file_icon_vite",
        "vite.renderer.config.js" to "file_icon_vite",
        "vite.renderer.config.mjs" to "file_icon_vite",
        "vite.renderer.config.mts" to "file_icon_vite",
        "vite.renderer.config.ts" to "file_icon_vite",
        "vitest.config.cjs" to "file_icon_vitest",
        "vitest.config.cts" to "file_icon_vitest",
        "vitest.config.js" to "file_icon_vitest",
        "vitest.config.mjs" to "file_icon_vitest",
        "vitest.config.mts" to "file_icon_vitest",
        "vitest.config.ts" to "file_icon_vitest",
        "webpack.base.cjs" to "file_icon_webpack",
        "webpack.base.cts" to "file_icon_webpack",
        "webpack.base.js" to "file_icon_webpack",
        "webpack.base.mjs" to "file_icon_webpack",
        "webpack.base.mts" to "file_icon_webpack",
        "webpack.base.ts" to "file_icon_webpack",
        "webpack.cjs" to "file_icon_webpack",
        "webpack.client.cjs" to "file_icon_webpack",
        "webpack.client.cts" to "file_icon_webpack",
        "webpack.client.js" to "file_icon_webpack",
        "webpack.client.mjs" to "file_icon_webpack",
        "webpack.client.mts" to "file_icon_webpack",
        "webpack.client.ts" to "file_icon_webpack",
        "webpack.common.cjs" to "file_icon_webpack",
        "webpack.common.cts" to "file_icon_webpack",
        "webpack.common.js" to "file_icon_webpack",
        "webpack.common.mjs" to "file_icon_webpack",
        "webpack.common.mts" to "file_icon_webpack",
        "webpack.common.ts" to "file_icon_webpack",
        "webpack.config.babel.js" to "file_icon_webpack",
        "webpack.config.babel.ts" to "file_icon_webpack",
        "webpack.config.base.babel.js" to "file_icon_webpack",
        "webpack.config.base.babel.ts" to "file_icon_webpack",
        "webpack.config.base.cjs" to "file_icon_webpack",
        "webpack.config.base.cts" to "file_icon_webpack",
        "webpack.config.base.js" to "file_icon_webpack",
        "webpack.config.base.mjs" to "file_icon_webpack",
        "webpack.config.base.mts" to "file_icon_webpack",
        "webpack.config.base.ts" to "file_icon_webpack",
        "webpack.config.cjs" to "file_icon_webpack",
        "webpack.config.client.cjs" to "file_icon_webpack",
        "webpack.config.client.cts" to "file_icon_webpack",
        "webpack.config.client.js" to "file_icon_webpack",
        "webpack.config.client.mjs" to "file_icon_webpack",
        "webpack.config.client.mts" to "file_icon_webpack",
        "webpack.config.client.ts" to "file_icon_webpack",
        "webpack.config.coffee" to "file_icon_webpack",
        "webpack.config.common.babel.js" to "file_icon_webpack",
        "webpack.config.common.babel.ts" to "file_icon_webpack",
        "webpack.config.common.cjs" to "file_icon_webpack",
        "webpack.config.common.cts" to "file_icon_webpack",
        "webpack.config.common.js" to "file_icon_webpack",
        "webpack.config.common.mjs" to "file_icon_webpack",
        "webpack.config.common.mts" to "file_icon_webpack",
        "webpack.config.common.ts" to "file_icon_webpack",
        "webpack.config.cts" to "file_icon_webpack",
        "webpack.config.dev.babel.js" to "file_icon_webpack",
        "webpack.config.dev.babel.ts" to "file_icon_webpack",
        "webpack.config.dev.cjs" to "file_icon_webpack",
        "webpack.config.dev.cts" to "file_icon_webpack",
        "webpack.config.dev.js" to "file_icon_webpack",
        "webpack.config.dev.mjs" to "file_icon_webpack",
        "webpack.config.dev.mts" to "file_icon_webpack",
        "webpack.config.dev.ts" to "file_icon_webpack",
        "webpack.config.js" to "file_icon_webpack",
        "webpack.config.mjs" to "file_icon_webpack",
        "webpack.config.mts" to "file_icon_webpack",
        "webpack.config.prod.babel.cjs" to "file_icon_webpack",
        "webpack.config.prod.babel.cts" to "file_icon_webpack",
        "webpack.config.prod.babel.js" to "file_icon_webpack",
        "webpack.config.prod.babel.mjs" to "file_icon_webpack",
        "webpack.config.prod.babel.mts" to "file_icon_webpack",
        "webpack.config.prod.babel.ts" to "file_icon_webpack",
        "webpack.config.prod.cjs" to "file_icon_webpack",
        "webpack.config.prod.cts" to "file_icon_webpack",
        "webpack.config.prod.js" to "file_icon_webpack",
        "webpack.config.prod.mjs" to "file_icon_webpack",
        "webpack.config.prod.mts" to "file_icon_webpack",
        "webpack.config.prod.ts" to "file_icon_webpack",
        "webpack.config.production.babel.js" to "file_icon_webpack",
        "webpack.config.production.babel.ts" to "file_icon_webpack",
        "webpack.config.production.cjs" to "file_icon_webpack",
        "webpack.config.production.cts" to "file_icon_webpack",
        "webpack.config.production.js" to "file_icon_webpack",
        "webpack.config.production.mjs" to "file_icon_webpack",
        "webpack.config.production.mts" to "file_icon_webpack",
        "webpack.config.production.ts" to "file_icon_webpack",
        "webpack.config.server.cjs" to "file_icon_webpack",
        "webpack.config.server.cts" to "file_icon_webpack",
        "webpack.config.server.js" to "file_icon_webpack",
        "webpack.config.server.mjs" to "file_icon_webpack",
        "webpack.config.server.mts" to "file_icon_webpack",
        "webpack.config.server.ts" to "file_icon_webpack",
        "webpack.config.staging.babel.js" to "file_icon_webpack",
        "webpack.config.staging.babel.ts" to "file_icon_webpack",
        "webpack.config.staging.cjs" to "file_icon_webpack",
        "webpack.config.staging.cts" to "file_icon_webpack",
        "webpack.config.staging.js" to "file_icon_webpack",
        "webpack.config.staging.mjs" to "file_icon_webpack",
        "webpack.config.staging.mts" to "file_icon_webpack",
        "webpack.config.staging.ts" to "file_icon_webpack",
        "webpack.config.test.cjs" to "file_icon_webpack",
        "webpack.config.test.cts" to "file_icon_webpack",
        "webpack.config.test.js" to "file_icon_webpack",
        "webpack.config.test.mjs" to "file_icon_webpack",
        "webpack.config.test.mts" to "file_icon_webpack",
        "webpack.config.test.ts" to "file_icon_webpack",
        "webpack.config.ts" to "file_icon_webpack",
        "webpack.config.vendor.cjs" to "file_icon_webpack",
        "webpack.config.vendor.cts" to "file_icon_webpack",
        "webpack.config.vendor.js" to "file_icon_webpack",
        "webpack.config.vendor.mjs" to "file_icon_webpack",
        "webpack.config.vendor.mts" to "file_icon_webpack",
        "webpack.config.vendor.production.cjs" to "file_icon_webpack",
        "webpack.config.vendor.production.cts" to "file_icon_webpack",
        "webpack.config.vendor.production.js" to "file_icon_webpack",
        "webpack.config.vendor.production.mjs" to "file_icon_webpack",
        "webpack.config.vendor.production.mts" to "file_icon_webpack",
        "webpack.config.vendor.production.ts" to "file_icon_webpack",
        "webpack.config.vendor.ts" to "file_icon_webpack",
        "webpack.cts" to "file_icon_webpack",
        "webpack.dev.cjs" to "file_icon_webpack",
        "webpack.dev.cts" to "file_icon_webpack",
        "webpack.dev.js" to "file_icon_webpack",
        "webpack.dev.mjs" to "file_icon_webpack",
        "webpack.dev.mts" to "file_icon_webpack",
        "webpack.dev.ts" to "file_icon_webpack",
        "webpack.development.cjs" to "file_icon_webpack",
        "webpack.development.cts" to "file_icon_webpack",
        "webpack.development.js" to "file_icon_webpack",
        "webpack.development.mjs" to "file_icon_webpack",
        "webpack.development.mts" to "file_icon_webpack",
        "webpack.development.ts" to "file_icon_webpack",
        "webpack.dist.cjs" to "file_icon_webpack",
        "webpack.dist.cts" to "file_icon_webpack",
        "webpack.dist.js" to "file_icon_webpack",
        "webpack.dist.mjs" to "file_icon_webpack",
        "webpack.dist.mts" to "file_icon_webpack",
        "webpack.dist.ts" to "file_icon_webpack",
        "webpack.js" to "file_icon_webpack",
        "webpack.mix.cjs" to "file_icon_webpack",
        "webpack.mix.cts" to "file_icon_webpack",
        "webpack.mix.js" to "file_icon_webpack",
        "webpack.mix.mjs" to "file_icon_webpack",
        "webpack.mix.mts" to "file_icon_webpack",
        "webpack.mix.ts" to "file_icon_webpack",
        "webpack.mjs" to "file_icon_webpack",
        "webpack.mts" to "file_icon_webpack",
        "webpack.prod.cjs" to "file_icon_webpack",
        "webpack.prod.config.cjs" to "file_icon_webpack",
        "webpack.prod.config.cts" to "file_icon_webpack",
        "webpack.prod.config.js" to "file_icon_webpack",
        "webpack.prod.config.mjs" to "file_icon_webpack",
        "webpack.prod.config.mts" to "file_icon_webpack",
        "webpack.prod.config.ts" to "file_icon_webpack",
        "webpack.prod.cts" to "file_icon_webpack",
        "webpack.prod.js" to "file_icon_webpack",
        "webpack.prod.mjs" to "file_icon_webpack",
        "webpack.prod.mts" to "file_icon_webpack",
        "webpack.prod.ts" to "file_icon_webpack",
        "webpack.production.cjs" to "file_icon_webpack",
        "webpack.production.cts" to "file_icon_webpack",
        "webpack.production.js" to "file_icon_webpack",
        "webpack.production.mjs" to "file_icon_webpack",
        "webpack.production.mts" to "file_icon_webpack",
        "webpack.production.ts" to "file_icon_webpack",
        "webpack.server.cjs" to "file_icon_webpack",
        "webpack.server.cts" to "file_icon_webpack",
        "webpack.server.js" to "file_icon_webpack",
        "webpack.server.mjs" to "file_icon_webpack",
        "webpack.server.mts" to "file_icon_webpack",
        "webpack.server.ts" to "file_icon_webpack",
        "webpack.test.cjs" to "file_icon_webpack",
        "webpack.test.cts" to "file_icon_webpack",
        "webpack.test.js" to "file_icon_webpack",
        "webpack.test.mjs" to "file_icon_webpack",
        "webpack.test.mts" to "file_icon_webpack",
        "webpack.test.ts" to "file_icon_webpack",
        "webpack.ts" to "file_icon_webpack",
        "webpackfile.cjs" to "file_icon_webpack",
        "webpackfile.cts" to "file_icon_webpack",
        "webpackfile.js" to "file_icon_webpack",
        "webpackfile.mjs" to "file_icon_webpack",
        "webpackfile.mts" to "file_icon_webpack",
        "webpackfile.ts" to "file_icon_webpack",
        "yarn" to "file_icon_yarn",
        "yarn.lock" to "file_icon_yarn",
    )

    private val fileExtensions: Map<String, String> = mapOf(
        "3mf" to "file_icon_model_3d",
        "7z" to "file_icon_archive",
        "aab" to "file_icon_pkg_apk",
        "accdb" to "file_icon_database",
        "actions.ts" to "file_icon_redux_actions",
        "afphoto" to "file_icon_image",
        "ai" to "file_icon_design",
        "aiff" to "file_icon_audio",
        "al" to "file_icon_code_green",
        "ami" to "file_icon_image",
        "antlers.html" to "file_icon_statamic_antlers",
        "apk" to "file_icon_pkg_apk",
        "apkm" to "file_icon_pkg_apk",
        "apks" to "file_icon_pkg_apk",
        "appimage" to "file_icon_pkg_linux",
        "apx" to "file_icon_image",
        "ase" to "file_icon_image",
        "aseprite" to "file_icon_image",
        "astro" to "file_icon_astro",
        "avi" to "file_icon_video",
        "avif" to "file_icon_image",
        "awk" to "file_icon_shell",
        "azw3" to "file_icon_ebook",
        "bash" to "file_icon_shell",
        "bat" to "file_icon_shell",
        "bazel" to "file_icon_starlark",
        "blade.php" to "file_icon_laravel",
        "blend" to "file_icon_model_3d",
        "bmap" to "file_icon_font",
        "bmp" to "file_icon_image",
        "bpg" to "file_icon_image",
        "brk" to "file_icon_image",
        "bru" to "file_icon_http",
        "bz2" to "file_icon_archive",
        "bzl" to "file_icon_starlark",
        "c" to "file_icon_c",
        "c++" to "file_icon_cplus",
        "cab" to "file_icon_archive",
        "cbr" to "file_icon_ebook",
        "cbz" to "file_icon_ebook",
        "cc" to "file_icon_cplus",
        "cer" to "file_icon_cert_pub",
        "cfc" to "file_icon_coldfusion",
        "cfm" to "file_icon_coldfusion",
        "cfml" to "file_icon_coldfusion",
        "cjs" to "file_icon_js",
        "clip" to "file_icon_image",
        "cls" to "file_icon_code_blue",
        "cmake" to "file_icon_cmake",
        "cmd" to "file_icon_shell",
        "cmx" to "file_icon_ocaml",
        "component.dart" to "file_icon_angular_component",
        "component.js" to "file_icon_angular_component",
        "component.ts" to "file_icon_angular_component",
        "containerignore" to "file_icon_docker",
        "cp" to "file_icon_cplus",
        "cpp" to "file_icon_cplus",
        "cpt" to "file_icon_image",
        "cr" to "file_icon_crystal",
        "crt" to "file_icon_cert_pub",
        "crx" to "file_icon_pkg_plugin",
        "cs" to "file_icon_csharp",
        "csh" to "file_icon_shell",
        "cshtml" to "file_icon_razor",
        "csproj" to "file_icon_visual_studio",
        "css" to "file_icon_brackets_sky",
        "csv" to "file_icon_csv",
        "csx" to "file_icon_csharp",
        "cu" to "file_icon_cuda",
        "cuh" to "file_icon_cuda",
        "cur" to "file_icon_image",
        "cxx" to "file_icon_cplus",
        "d.cts" to "file_icon_ts_types",
        "d.mts" to "file_icon_ts_types",
        "d.ts" to "file_icon_ts_types",
        "dart" to "file_icon_dart",
        "db" to "file_icon_data_db",
        "db3" to "file_icon_database",
        "dds" to "file_icon_image",
        "deb" to "file_icon_pkg_linux",
        "deno" to "file_icon_deno",
        "dio" to "file_icon_drawio",
        "directive.dart" to "file_icon_angular_directive",
        "directive.js" to "file_icon_angular_directive",
        "directive.ts" to "file_icon_angular_directive",
        "djvu" to "file_icon_ebook",
        "dmg" to "file_icon_pkg_mac",
        "dmn" to "file_icon_xml",
        "dng" to "file_icon_image",
        "doc" to "file_icon_office_word",
        "dockerfile" to "file_icon_docker",
        "dockerignore" to "file_icon_docker",
        "docx" to "file_icon_office_word",
        "dps" to "file_icon_office_ppt",
        "drawio" to "file_icon_drawio",
        "dtd" to "file_icon_xml",
        "dtx" to "file_icon_tex",
        "dwg" to "file_icon_cad_dwg",
        "dxf" to "file_icon_cad_dxf",
        "earthlyignore" to "file_icon_earthfile",
        "editorconfig" to "file_icon_editorconfig",
        "eex" to "file_icon_elixir",
        "effects.ts" to "file_icon_redux_effects",
        "env" to "file_icon_gear",
        "eot" to "file_icon_font",
        "eps" to "file_icon_design",
        "epub" to "file_icon_ebook",
        "erb" to "file_icon_ruby",
        "erl" to "file_icon_erlang",
        "et" to "file_icon_office_excel",
        "ex" to "file_icon_elixir",
        "exe" to "file_icon_pkg_win",
        "exp" to "file_icon_shell",
        "exr" to "file_icon_image",
        "exs" to "file_icon_elixir",
        "f" to "file_icon_fortran",
        "f03" to "file_icon_fortran",
        "f90" to "file_icon_fortran",
        "f95" to "file_icon_fortran",
        "facade.ts" to "file_icon_redux_facade",
        "fb2" to "file_icon_ebook",
        "fbx" to "file_icon_model_3d",
        "fc" to "file_icon_func",
        "fig" to "file_icon_design",
        "fish" to "file_icon_shell",
        "flac" to "file_icon_audio",
        "flv" to "file_icon_video",
        "fnt" to "file_icon_font",
        "font" to "file_icon_font",
        "fonts" to "file_icon_font",
        "for" to "file_icon_fortran",
        "fpx" to "file_icon_image",
        "freezed.dart" to "file_icon_dart",
        "fs" to "file_icon_fsharp",
        "fsi" to "file_icon_fsharp",
        "fsproj" to "file_icon_fsharp",
        "fsx" to "file_icon_fsharp",
        "g.dart" to "file_icon_dart",
        "gbr" to "file_icon_image",
        "gif" to "file_icon_gif",
        "gifv" to "file_icon_video",
        "glb" to "file_icon_model_3d",
        "gleam" to "file_icon_gleam",
        "gltf" to "file_icon_model_3d",
        "go" to "file_icon_go",
        "go.mod" to "file_icon_go_mod",
        "gql" to "file_icon_graphql",
        "gradle" to "file_icon_gradle",
        "graphql" to "file_icon_graphql",
        "guard.dart" to "file_icon_angular_guard",
        "guard.js" to "file_icon_angular_guard",
        "guard.ts" to "file_icon_angular_guard",
        "gz" to "file_icon_archive",
        "h" to "file_icon_h",
        "haml" to "file_icon_haml",
        "har" to "file_icon_net_capture",
        "heex" to "file_icon_elixir",
        "heic" to "file_icon_image",
        "heif" to "file_icon_image",
        "hrl" to "file_icon_erlang",
        "hs" to "file_icon_haskell",
        "htaccess" to "file_icon_document",
        "html" to "file_icon_code_orange",
        "html.twig" to "file_icon_twig",
        "http" to "file_icon_http",
        "i" to "file_icon_c",
        "ico" to "file_icon_image",
        "iges" to "file_icon_model_3d",
        "igs" to "file_icon_model_3d",
        "ii" to "file_icon_cplus",
        "img" to "file_icon_disk_iso",
        "iml" to "file_icon_xml",
        "indd" to "file_icon_design",
        "ipa" to "file_icon_pkg_ipa",
        "ipynb" to "file_icon_notebook",
        "iso" to "file_icon_disk_iso",
        "jade" to "file_icon_pug",
        "jar" to "file_icon_pkg_java",
        "java" to "file_icon_java",
        "jb2" to "file_icon_image",
        "jbig2" to "file_icon_image",
        "jenkins" to "file_icon_jenkins",
        "jenkinsfile" to "file_icon_jenkins",
        "jfif" to "file_icon_image",
        "jl" to "file_icon_julia",
        "jng" to "file_icon_image",
        "jpeg" to "file_icon_image",
        "jpg" to "file_icon_image",
        "js" to "file_icon_js",
        "json" to "file_icon_brackets_yellow",
        "jsp" to "file_icon_java",
        "jsx" to "file_icon_react",
        "jxr" to "file_icon_image",
        "key" to "file_icon_office_ppt",
        "kra" to "file_icon_image",
        "ksh" to "file_icon_shell",
        "kt" to "file_icon_kotlin",
        "kts" to "file_icon_kotlin",
        "lang" to "file_icon_i18n",
        "latex" to "file_icon_tex",
        "leex" to "file_icon_elixir",
        "liquid" to "file_icon_liquid",
        "lock" to "file_icon_lock",
        "ltx" to "file_icon_tex",
        "lua" to "file_icon_lua",
        "luau" to "file_icon_luau",
        "lucee" to "file_icon_coldfusion",
        "lz4" to "file_icon_archive",
        "m2v" to "file_icon_video",
        "m4a" to "file_icon_audio",
        "m4v" to "file_icon_video",
        "manifest" to "file_icon_xml",
        "mcaddon" to "file_icon_minecraft",
        "mcfunction" to "file_icon_minecraft",
        "mcmeta" to "file_icon_minecraft",
        "mcpack" to "file_icon_minecraft",
        "mcstructure" to "file_icon_minecraft",
        "mcworld" to "file_icon_minecraft",
        "md" to "file_icon_markdown",
        "mdb" to "file_icon_database",
        "mdoc" to "file_icon_markdoc",
        "mdp" to "file_icon_image",
        "mdx" to "file_icon_mdx",
        "mi" to "file_icon_c",
        "mii" to "file_icon_cplus",
        "mjs" to "file_icon_js",
        "mkv" to "file_icon_video",
        "ml" to "file_icon_ocaml",
        "mli" to "file_icon_ocaml",
        "mm" to "file_icon_cplus",
        "mo" to "file_icon_i18n",
        "mobi" to "file_icon_ebook",
        "module.dart" to "file_icon_angular_module",
        "module.js" to "file_icon_angular_module",
        "module.ts" to "file_icon_angular_module",
        "mongodb" to "file_icon_mongo",
        "mov" to "file_icon_video",
        "mp2" to "file_icon_video",
        "mp3" to "file_icon_audio",
        "mp4" to "file_icon_video",
        "mpe" to "file_icon_video",
        "mpeg" to "file_icon_video",
        "mpg" to "file_icon_video",
        "mpv" to "file_icon_video",
        "mrf" to "file_icon_font",
        "mrs" to "file_icon_net_capture",
        "msi" to "file_icon_pkg_win",
        "netlify" to "file_icon_netlify",
        "nix" to "file_icon_nix",
        "njk" to "file_icon_nunjucks",
        "ntf" to "file_icon_font",
        "nu" to "file_icon_shell",
        "numbers" to "file_icon_office_excel",
        "nunjucks" to "file_icon_nunjucks",
        "obj" to "file_icon_model_3d",
        "odp" to "file_icon_office_ppt",
        "ods" to "file_icon_office_excel",
        "odt" to "file_icon_office_word",
        "odttf" to "file_icon_font",
        "ogg" to "file_icon_video",
        "ogv" to "file_icon_video",
        "ora" to "file_icon_image",
        "otf" to "file_icon_media_font",
        "pages" to "file_icon_office_word",
        "parquet" to "file_icon_data_db",
        "patch" to "file_icon_patch",
        "pbm" to "file_icon_image",
        "pcap" to "file_icon_net_capture",
        "pcapng" to "file_icon_net_capture",
        "pcss" to "file_icon_postcss",
        "pdb" to "file_icon_database",
        "pdf" to "file_icon_doc_pdf",
        "pdn" to "file_icon_image",
        "pgf" to "file_icon_image",
        "pgm" to "file_icon_image",
        "pgsql" to "file_icon_database",
        "pic" to "file_icon_image",
        "pipe.dart" to "file_icon_angular_pipe",
        "pipe.js" to "file_icon_angular_pipe",
        "pipe.ts" to "file_icon_angular_pipe",
        "pkb" to "file_icon_database",
        "pkg" to "file_icon_pkg_mac",
        "pkl" to "file_icon_pkl",
        "pks" to "file_icon_database",
        "plist" to "file_icon_xml",
        "png" to "file_icon_image",
        "pnm" to "file_icon_image",
        "po" to "file_icon_i18n",
        "postgres" to "file_icon_database",
        "pot" to "file_icon_i18n",
        "ppm" to "file_icon_image",
        "ppt" to "file_icon_office_ppt",
        "pptx" to "file_icon_office_ppt",
        "prisma" to "file_icon_prisma",
        "project" to "file_icon_xml",
        "proto" to "file_icon_proto",
        "ps1" to "file_icon_shell",
        "ps1xml" to "file_icon_shell",
        "psb" to "file_icon_image",
        "psc1" to "file_icon_shell",
        "psd" to "file_icon_design",
        "psd1" to "file_icon_shell",
        "psm1" to "file_icon_shell",
        "psql" to "file_icon_database",
        "pssc" to "file_icon_shell",
        "psv" to "file_icon_csv",
        "pug" to "file_icon_pug",
        "pulumi" to "file_icon_pulumi",
        "py" to "file_icon_python",
        "python" to "file_icon_python",
        "qt" to "file_icon_video",
        "r" to "file_icon_r",
        "rar" to "file_icon_archive",
        "raw" to "file_icon_image",
        "rb" to "file_icon_ruby",
        "reb" to "file_icon_image",
        "reducer.ts" to "file_icon_redux_reducer",
        "res" to "file_icon_rescript",
        "resi" to "file_icon_rescript_interface",
        "rest" to "file_icon_http",
        "resx" to "file_icon_xml",
        "rm" to "file_icon_video",
        "rmd" to "file_icon_r",
        "rmvb" to "file_icon_video",
        "ron" to "file_icon_rust",
        "rpm" to "file_icon_pkg_linux",
        "rs" to "file_icon_rust",
        "rtf" to "file_icon_office_word",
        "ruleset" to "file_icon_visual_studio",
        "sai" to "file_icon_image",
        "sass" to "file_icon_sass",
        "sbt" to "file_icon_sbt",
        "sc" to "file_icon_scala",
        "scala" to "file_icon_scala",
        "scss" to "file_icon_sass",
        "selector.ts" to "file_icon_redux_selector",
        "selectors.ts" to "file_icon_redux_selector",
        "service.dart" to "file_icon_angular_service",
        "service.js" to "file_icon_angular_service",
        "service.ts" to "file_icon_angular_service",
        "sh" to "file_icon_shell",
        "sketch" to "file_icon_design",
        "sln" to "file_icon_visual_studio",
        "sol" to "file_icon_solidity",
        "spec.js" to "file_icon_js_test",
        "spec.jsx" to "file_icon_react_test",
        "spec.mjs" to "file_icon_js_test",
        "spec.ts" to "file_icon_ts_test",
        "spec.tsx" to "file_icon_react_test",
        "sql" to "file_icon_database",
        "sqlite" to "file_icon_data_db",
        "sqlite3" to "file_icon_data_db",
        "srs" to "file_icon_net_capture",
        "ssh_config" to "file_icon_shell",
        "sss" to "file_icon_postcss",
        "step" to "file_icon_model_3d",
        "stl" to "file_icon_model_3d",
        "stories.js" to "file_icon_storybook",
        "stories.jsx" to "file_icon_storybook",
        "stories.mdx" to "file_icon_storybook",
        "stories.svelte" to "file_icon_storybook",
        "stories.ts" to "file_icon_storybook",
        "stories.tsx" to "file_icon_storybook",
        "story.js" to "file_icon_storybook",
        "story.jsx" to "file_icon_storybook",
        "story.mdx" to "file_icon_storybook",
        "story.ts" to "file_icon_storybook",
        "story.tsx" to "file_icon_storybook",
        "stp" to "file_icon_model_3d",
        "sty" to "file_icon_tex",
        "styl" to "file_icon_stylus",
        "stylelint" to "file_icon_stylelint",
        "sui" to "file_icon_font",
        "suit" to "file_icon_font",
        "suo" to "file_icon_visual_studio",
        "svelte" to "file_icon_svelte",
        "svelte.ts" to "file_icon_svelte_ts",
        "svg" to "file_icon_svg",
        "svgx" to "file_icon_image",
        "svx" to "file_icon_svx",
        "swift" to "file_icon_swift",
        "tar" to "file_icon_archive",
        "tcsh" to "file_icon_shell",
        "test" to "file_icon_code_orange",
        "test.js" to "file_icon_js_test",
        "test.jsx" to "file_icon_react_test",
        "test.mjs" to "file_icon_js_test",
        "test.ts" to "file_icon_ts_test",
        "test.tsx" to "file_icon_react_test",
        "tex" to "file_icon_tex",
        "tf" to "file_icon_terraform",
        "tf.json" to "file_icon_terraform",
        "tfstate" to "file_icon_terraform",
        "tfvars" to "file_icon_terraform",
        "tga" to "file_icon_image",
        "tgz" to "file_icon_archive",
        "tif" to "file_icon_image",
        "tiff" to "file_icon_image",
        "tmlanguage" to "file_icon_xml",
        "toml" to "file_icon_gear",
        "ts" to "file_icon_ts",
        "tsconfig.json" to "file_icon_tsconfig",
        "tsv" to "file_icon_csv",
        "tsx" to "file_icon_react_ts",
        "ttc" to "file_icon_font",
        "ttf" to "file_icon_media_font",
        "twig" to "file_icon_twig",
        "txt" to "file_icon_document",
        "usdz" to "file_icon_model_3d",
        "v" to "file_icon_v",
        "vb" to "file_icon_visual_studio",
        "vbs" to "file_icon_visual_studio",
        "vcxitems" to "file_icon_visual_studio",
        "vcxitems.filters" to "file_icon_visual_studio",
        "vcxproj" to "file_icon_visual_studio",
        "vcxproj.filters" to "file_icon_visual_studio",
        "vercel" to "file_icon_vercel",
        "vob" to "file_icon_video",
        "vsix" to "file_icon_pkg_plugin",
        "vsixmanifest" to "file_icon_puzzle",
        "war" to "file_icon_pkg_java",
        "wav" to "file_icon_audio",
        "webm" to "file_icon_video",
        "webp" to "file_icon_image",
        "wma" to "file_icon_audio",
        "wmv" to "file_icon_video",
        "woff" to "file_icon_media_font",
        "woff2" to "file_icon_media_font",
        "wps" to "file_icon_office_word",
        "xapk" to "file_icon_pkg_apk",
        "xcf" to "file_icon_image",
        "xd" to "file_icon_design",
        "xls" to "file_icon_office_excel",
        "xlsm" to "file_icon_csv",
        "xlsx" to "file_icon_office_excel",
        "xml" to "file_icon_xml",
        "xml.dist" to "file_icon_xml",
        "xml.dist.sample" to "file_icon_xml",
        "xpi" to "file_icon_pkg_plugin",
        "xquery" to "file_icon_xml",
        "xsd" to "file_icon_xml",
        "xsl" to "file_icon_xml",
        "xslt" to "file_icon_xml",
        "xz" to "file_icon_archive",
        "yaml" to "file_icon_yaml",
        "yaml-tmlanguage" to "file_icon_yaml",
        "yaml.dist" to "file_icon_yaml",
        "yml" to "file_icon_yaml",
        "yml.dist" to "file_icon_yaml",
        "yuv" to "file_icon_video",
        "zig" to "file_icon_zig",
        "zip" to "file_icon_archive",
        "zsh" to "file_icon_shell",
        "zst" to "file_icon_archive",
    )
}
