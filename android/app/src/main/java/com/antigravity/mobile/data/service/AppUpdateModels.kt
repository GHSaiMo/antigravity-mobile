package com.antigravity.mobile.data.service

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/**
 * Metadata for an Android APK release fetched from GitHub Releases or mirror fallback.
 */
data class AppReleaseInfo(
    val tagName: String,
    val versionName: String,
    val apkFileName: String,
    val directDownloadUrl: String,
    val mirrorDownloadUrl: String,
    val mirrorDownloadUrls: List<String> = listOf(mirrorDownloadUrl),
    val expectedSha256: String? = null,
    val sizeBytes: Long = -1L,
    val releaseNotes: String = "",
    val releasePageUrl: String = "",
    val usedMirrorForCheck: Boolean = false
)

/**
 * Update track for direct-distribution APK checks.
 * Strictly used by the `direct` flavor; the `play` flavor remains a zero-permission no-op.
 */
enum class AppUpdateChannel(val prefValue: String) {
    STABLE("stable"),
    BETA("beta");

    companion object {
        fun fromPrefValue(raw: String?): AppUpdateChannel? {
            return when (raw?.trim()?.lowercase()) {
                STABLE.prefValue -> STABLE
                BETA.prefValue -> BETA
                else -> null
            }
        }
    }
}

/**
 * State machine shared by the restrained Settings update row and optional badge indicator.
 */
sealed class AppUpdateState {
    data object Idle : AppUpdateState()
    data object Checking : AppUpdateState()
    data class UpToDate(
        val currentVersion: String,
        val checkedAtMs: Long,
        val channel: AppUpdateChannel = AppUpdateChannel.STABLE
    ) : AppUpdateState()

    data class Available(
        val release: AppReleaseInfo
    ) : AppUpdateState()

    data class Downloading(
        val release: AppReleaseInfo,
        val downloadedBytes: Long,
        val totalBytes: Long,
        val usingMirror: Boolean,
        val speedBytesPerSec: Long = 0L,
        val selectingChannel: Boolean = false
    ) : AppUpdateState()

    data class ReadyToInstall(
        val release: AppReleaseInfo,
        val apkFilePath: String,
        val signatureDiffers: Boolean = false
    ) : AppUpdateState()

    data class NeedsInstallPermission(
        val release: AppReleaseInfo,
        val apkFilePath: String,
        val signatureDiffers: Boolean = false
    ) : AppUpdateState()

    data class Error(
        val message: String,
        val release: AppReleaseInfo? = null
    ) : AppUpdateState()
}

@Serializable
internal data class GitHubReleasePayload(
    @SerialName("tag_name") val tagName: String = "",
    @SerialName("html_url") val htmlUrl: String = "",
    val body: String? = null,
    val draft: Boolean = false,
    val prerelease: Boolean = false,
    val assets: List<GitHubReleaseAssetPayload> = emptyList()
)

@Serializable
internal data class GitHubReleaseAssetPayload(
    val name: String = "",
    val size: Long = -1L,
    val digest: String? = null,
    @SerialName("browser_download_url") val browserDownloadUrl: String = ""
)

/**
 * Pure-Kotlin helpers for SemVer comparison, GitHub Release JSON parsing,
 * checksums.txt parsing, and mirror URL generation.
 */
object AppUpdateParser {
    const val REPO_SLUG = "GHSaiMo/antigravity-mobile"
    const val BETA_RELEASE_TAG = "beta"
    const val GITHUB_LATEST_API_URL = "https://api.github.com/repos/$REPO_SLUG/releases/latest"
    const val GITHUB_BETA_API_URL = "https://api.github.com/repos/$REPO_SLUG/releases/tags/$BETA_RELEASE_TAG"
    const val MIRROR_PREFIX = "https://ghfast.top/"
    val DOWNLOAD_MIRROR_PREFIXES: List<String> = listOf(
        "https://edgeone.gh-proxy.com/",
        "https://gh-proxy.org/",
        "https://ghfast.top/",
        "https://ghproxy.net/"
    )
    val RAW_MIRROR_PREFIXES: List<String> = listOf(
        "https://ghfast.top/",
        "https://ghproxy.net/"
    )
    const val GITHUB_LATEST_CHECKSUMS_URL =
        "https://github.com/$REPO_SLUG/releases/latest/download/checksums.txt"
    const val GITHUB_BETA_CHECKSUMS_URL =
        "https://github.com/$REPO_SLUG/releases/download/$BETA_RELEASE_TAG/checksums.txt"
    const val MIRROR_LATEST_CHECKSUMS_URL =
        "${MIRROR_PREFIX}$GITHUB_LATEST_CHECKSUMS_URL"
    const val MIRROR_RELEASE_NOTES_URL =
        "${MIRROR_PREFIX}https://raw.githubusercontent.com/$REPO_SLUG/main/.github/release_notes.md"

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = true
    }

    private val checksumLineRegex = Regex("""^\s*([0-9a-fA-F]{64})\s+\*?(\S+)\s*$""")
    private val sha256DigestRegex = Regex("""^sha256:([0-9a-fA-F]{64})$""", RegexOption.IGNORE_CASE)
    private val safeApkFileNameRegex = Regex("""^[A-Za-z0-9][A-Za-z0-9._-]{0,127}\.apk$""", RegexOption.IGNORE_CASE)
    private val apkVersionRegex = Regex("""(?i)multigravity-v?(\d+(?:\.\d+)+[a-zA-Z0-9._-]*)\.apk$""")

    /**
     * Validates that an APK asset filename is a clean single-segment basename with no path traversal
     * (`..`, `/`, `\`) or control characters.
     */
    internal fun sanitizeApkFileName(raw: String?): String? {
        val candidate = raw?.trim().orEmpty()
        if (candidate.isEmpty() || candidate.contains("..") || candidate.contains('/') || candidate.contains('\\')) {
            return null
        }
        return candidate.takeIf { safeApkFileNameRegex.matches(it) }
    }
    private val headingRegex = Regex("""^#{1,3}\s+(.+)$""")
    private val anyHeadingPrefixRegex = Regex("""^#{1,6}\s+""")
    private val markdownLinkRegex = Regex("""\[([^\]]+)\]\((https?://[^)\s]+)\)""")
    private val nestedBulletRegex = Regex("""^(\s{2,})[-*]\s+(.*)$""")
    private val topBulletRegex = Regex("""^[-*]\s+(.*)$""")
    private val blockquotePrefixRegex = Regex("""^>+\s*""")
    private val horizontalRuleRegex = Regex("""^[-*_]{3,}$""")

    fun normalizeVersion(raw: String): String {
        return raw.trim().removePrefix("v").removePrefix("V").trim()
    }

    private fun isValidSemVer(raw: String): Boolean {
        val norm = normalizeVersion(raw)
        if (norm.isBlank()) return false
        val (core, pre) = splitPreRelease(norm)
        if (parseCoreNumbers(core).isEmpty()) return false
        if (pre != null && pre.isBlank()) return false
        return true
    }

    /**
     * Returns true iff [raw] is a valid SemVer pre-release (e.g. `1.3.4-beta.4`, `v1.3.4-rc.1`).
     * Build metadata (`1.3.4+75`) without a `-prerelease` segment is not treated as pre-release.
     */
    fun isPreReleaseVersion(raw: String): Boolean {
        val norm = normalizeVersion(raw)
        if (norm.isBlank()) return false
        val (core, pre) = splitPreRelease(norm)
        return parseCoreNumbers(core).isNotEmpty() && !pre.isNullOrBlank()
    }

    /**
     * Resolves the active direct-update channel from persisted preference and installed version.
     * - Explicit persisted preference (`stable` or `beta`) always takes precedence.
     * - When no preference is stored yet, pre-release installs default to [AppUpdateChannel.BETA]
     *   and stable installs default to [AppUpdateChannel.STABLE].
     */
    fun resolveEffectiveChannel(
        storedPrefValue: String?,
        installedVersion: String
    ): AppUpdateChannel {
        AppUpdateChannel.fromPrefValue(storedPrefValue)?.let { return it }
        return if (isPreReleaseVersion(installedVersion)) {
            AppUpdateChannel.BETA
        } else {
            AppUpdateChannel.STABLE
        }
    }

    /**
     * Returns true when an existing pre-release install has no persisted preference yet and should
     * persist [AppUpdateChannel.BETA] so it stays subscribed across subsequent Stable releases.
     */
    fun shouldPersistAutoBetaChannel(
        storedPrefValue: String?,
        installedVersion: String
    ): Boolean {
        return AppUpdateChannel.fromPrefValue(storedPrefValue) == null &&
            isPreReleaseVersion(installedVersion)
    }

    /**
     * Selects the effective update candidate for a pre-release install tracking both Stable and
     * rolling Beta channels:
     * - Returns [beta] only when [beta] is strictly newer than [stable] under SemVer rules.
     * - Automatically prefers [stable] once Stable reaches or surpasses Beta (seamless return to Stable).
     */
    fun selectPreferredRelease(
        stable: AppReleaseInfo?,
        beta: AppReleaseInfo?
    ): AppReleaseInfo? {
        if (stable == null) return beta
        if (beta == null) return stable
        return if (isNewerVersion(beta.versionName, stable.versionName)) beta else stable
    }

    /**
     * Returns true iff [remote] is strictly newer than [current] under SemVer rules.
     * Examples: "v1.2.7" > "1.2.6", "1.2.10" > "1.2.9", "1.2.7" > "1.2.7-beta.1".
     */
    fun isNewerVersion(remote: String, current: String): Boolean {
        val rNorm = normalizeVersion(remote)
        val cNorm = normalizeVersion(current)
        if (rNorm.isBlank() || cNorm.isBlank() || rNorm.equals(cNorm, ignoreCase = true)) {
            return false
        }

        val (rCore, rPre) = splitPreRelease(rNorm)
        val (cCore, cPre) = splitPreRelease(cNorm)
        val rNums = parseCoreNumbers(rCore)
        val cNums = parseCoreNumbers(cCore)
        if (rNums.isEmpty() || cNums.isEmpty()) return false

        val maxLen = maxOf(rNums.size, cNums.size)
        for (i in 0 until maxLen) {
            val rv = rNums.getOrElse(i) { 0 }
            val cv = cNums.getOrElse(i) { 0 }
            if (rv != cv) return rv > cv
        }

        // Same numeric core: stable release is newer than a pre-release.
        if (rPre == null && cPre != null) return true
        if (rPre != null && cPre == null) return false
        if (rPre != null && cPre != null) return comparePreRelease(rPre, cPre) > 0
        return false
    }

    /**
     * Compares SemVer 2.0.0 pre-release strings dot-by-dot:
     * - Numeric identifiers are compared numerically (so `beta.10` > `beta.2`).
     * - Numeric identifiers always have lower precedence than non-numeric identifiers.
     * - Larger set of pre-release fields has higher precedence if all preceding fields match.
     */
    private fun comparePreRelease(a: String, b: String): Int {
        val aParts = a.split('.')
        val bParts = b.split('.')
        val minLen = minOf(aParts.size, bParts.size)
        for (i in 0 until minLen) {
            val ap = aParts[i]
            val bp = bParts[i]
            if (ap == bp) continue
            val an = ap.toLongOrNull()
            val bn = bp.toLongOrNull()
            return when {
                an != null && bn != null -> an.compareTo(bn)
                an != null -> -1
                bn != null -> 1
                else -> ap.compareTo(bp)
            }
        }
        return aParts.size.compareTo(bParts.size)
    }

    private fun splitPreRelease(version: String): Pair<String, String?> {
        val clean = version.substringBefore('+')
        val dashIdx = clean.indexOf('-')
        return if (dashIdx >= 0) {
            clean.substring(0, dashIdx) to clean.substring(dashIdx + 1)
        } else {
            clean to null
        }
    }

    private fun parseCoreNumbers(core: String): List<Int> {
        val parts = core.split('.')
        val nums = ArrayList<Int>(parts.size)
        for (part in parts) {
            val v = part.toIntOrNull() ?: return emptyList()
            nums.add(v)
        }
        return nums
    }

    fun buildMirrorUrl(githubUrl: String, prefix: String = MIRROR_PREFIX): String {
        val trimmed = githubUrl.trim()
        return if (trimmed.startsWith(prefix)) trimmed else "$prefix$trimmed"
    }

    fun buildMirrorUrls(githubUrl: String): List<String> {
        val trimmed = githubUrl.trim()
        if (trimmed.isBlank()) return emptyList()
        return DOWNLOAD_MIRROR_PREFIXES.map { prefix ->
            buildMirrorUrl(trimmed, prefix)
        }.distinct()
    }

    fun buildLatestChecksumsMirrorUrls(): List<String> {
        return buildMirrorUrls(GITHUB_LATEST_CHECKSUMS_URL)
    }

    fun buildBetaChecksumsMirrorUrls(): List<String> {
        return buildMirrorUrls(GITHUB_BETA_CHECKSUMS_URL)
    }

    fun buildReleaseNotesMirrorUrls(tagName: String): List<String> {
        val normalizedTag = tagName.trim().takeIf { it.isNotBlank() }
        val rawUrls = buildList {
            if (normalizedTag != null) {
                add("https://raw.githubusercontent.com/$REPO_SLUG/$normalizedTag/.github/release_notes.md")
            }
            add("https://raw.githubusercontent.com/$REPO_SLUG/main/.github/release_notes.md")
        }
        return rawUrls.flatMap { rawUrl ->
            RAW_MIRROR_PREFIXES.map { prefix -> buildMirrorUrl(rawUrl, prefix) }
        }.distinct()
    }

    fun buildBetaReleaseNotesMirrorUrls(versionTag: String): List<String> {
        val normalizedTag = versionTag.trim().takeIf { it.isNotBlank() }
        val rawUrls = buildList {
            if (normalizedTag != null && !normalizedTag.equals(BETA_RELEASE_TAG, ignoreCase = true)) {
                add("https://raw.githubusercontent.com/$REPO_SLUG/$normalizedTag/.github/prerelease_notes.md")
            }
            add("https://raw.githubusercontent.com/$REPO_SLUG/$BETA_RELEASE_TAG/.github/prerelease_notes.md")
        }
        return rawUrls.flatMap { rawUrl ->
            RAW_MIRROR_PREFIXES.map { prefix -> buildMirrorUrl(rawUrl, prefix) }
        }.distinct()
    }

    fun parseGitHubAssetDigest(digest: String?): String? {
        val raw = digest?.trim() ?: return null
        val match = sha256DigestRegex.matchEntire(raw) ?: return null
        return match.groupValues[1].lowercase()
    }

    /**
     * Parses `checksums.txt` and returns `(apkFileName, lowercaseSha256)` for the Android APK line.
     * When [preferredFileName] is provided, only that exact APK entry is accepted (fail-closed).
     */
    fun parseApkChecksum(
        checksumsText: String,
        preferredFileName: String? = null
    ): Pair<String, String>? {
        val targetName = preferredFileName?.trim()?.takeIf { it.isNotBlank() }
        var best: Pair<String, String>? = null
        var bestVersion: String? = null
        for (line in checksumsText.lineSequence()) {
            val match = checksumLineRegex.matchEntire(line) ?: continue
            val hash = match.groupValues[1].lowercase()
            val rawName = match.groupValues[2].substringAfterLast('/').substringAfterLast('\\')
            val fileName = sanitizeApkFileName(rawName) ?: continue
            if (targetName != null) {
                if (fileName.equals(targetName, ignoreCase = true)) {
                    return fileName to hash
                }
                continue
            }
            val candidateVersion = extractVersionFromApkFileName(fileName)
            if (best == null ||
                (candidateVersion != null && (bestVersion == null || isNewerVersion(candidateVersion, bestVersion)))
            ) {
                best = fileName to hash
                bestVersion = candidateVersion
            }
        }
        return best
    }

    fun extractVersionFromApkFileName(apkFileName: String): String? {
        val base = apkFileName.substringAfterLast('/')
        val match = apkVersionRegex.find(base) ?: return null
        return normalizeVersion(match.groupValues[1])
    }

    /**
     * Parses a GitHub Release JSON payload (`/releases/latest` or `/releases/tags/beta`) into an
     * [AppReleaseInfo] + optional checksums asset URL.
     *
     * When [allowPrerelease] is false (default, Stable track), pre-release payloads and SemVer
     * pre-release versions are strictly rejected. For rolling channel tags such as `beta`, the
     * semantic version is extracted from the APK asset filename while preserving `tagName = "beta"`.
     */
    fun parseGitHubRelease(
        jsonBody: String,
        allowPrerelease: Boolean = false
    ): Pair<AppReleaseInfo, String?>? {
        val payload = runCatching {
            json.decodeFromString<GitHubReleasePayload>(jsonBody)
        }.getOrNull() ?: return null

        if (payload.draft) return null
        if (!allowPrerelease && payload.prerelease) return null
        val apkAsset = payload.assets
            .filter { asset ->
                sanitizeApkFileName(asset.name) != null &&
                    asset.browserDownloadUrl.startsWith("https://")
            }
            .reduceOrNull { best, candidate ->
                val bestVer = extractVersionFromApkFileName(best.name)
                val candVer = extractVersionFromApkFileName(candidate.name)
                when {
                    candVer != null && bestVer == null -> candidate
                    candVer != null && bestVer != null && isNewerVersion(candVer, bestVer) -> candidate
                    else -> best
                }
            } ?: return null
        val safeApkName = sanitizeApkFileName(apkAsset.name) ?: return null

        val apkVersion = extractVersionFromApkFileName(safeApkName)
        val tag = payload.tagName.trim().ifBlank {
            apkVersion?.let { "v$it" } ?: return null
        }
        val normalizedTag = normalizeVersion(tag)
        val version = when {
            isValidSemVer(normalizedTag) -> normalizedTag
            apkVersion != null && isValidSemVer(apkVersion) -> apkVersion
            else -> return null
        }
        if (!allowPrerelease && isPreReleaseVersion(version)) return null

        val checksumsUrl = payload.assets.firstOrNull { asset ->
            asset.name.equals("checksums.txt", ignoreCase = true) &&
                asset.browserDownloadUrl.startsWith("https://")
        }?.browserDownloadUrl

        val safeReleasePageUrl = payload.htmlUrl.trim()
            .takeIf { it.startsWith("https://", ignoreCase = true) }
            ?: "https://github.com/$REPO_SLUG/releases/tag/$tag"

        val release = AppReleaseInfo(
            tagName = tag,
            versionName = version,
            apkFileName = safeApkName,
            directDownloadUrl = apkAsset.browserDownloadUrl,
            mirrorDownloadUrl = buildMirrorUrl(apkAsset.browserDownloadUrl),
            mirrorDownloadUrls = buildMirrorUrls(apkAsset.browserDownloadUrl),
            expectedSha256 = parseGitHubAssetDigest(apkAsset.digest),
            sizeBytes = apkAsset.size,
            releaseNotes = payload.body.orEmpty().trim(),
            releasePageUrl = safeReleasePageUrl,
            usedMirrorForCheck = false
        )
        return release to checksumsUrl
    }

    /**
     * Builds an [AppReleaseInfo] purely from `checksums.txt` (used when GitHub API is unreachable in Mainland China).
     * For the rolling Beta channel, pass [releaseTagOverride] = [BETA_RELEASE_TAG] and [allowPrerelease] = true
     * so download and release-page URLs resolve under `releases/download/beta/` and `releases/tag/beta`.
     */
    fun buildReleaseFromChecksums(
        checksumsText: String,
        releaseNotes: String = "",
        releaseTagOverride: String? = null,
        allowPrerelease: Boolean = false
    ): AppReleaseInfo? {
        val (apkFileName, sha256) = parseApkChecksum(checksumsText) ?: return null
        val version = extractVersionFromApkFileName(apkFileName) ?: return null
        if (!isValidSemVer(version)) return null
        if (!allowPrerelease && isPreReleaseVersion(version)) return null
        val tag = releaseTagOverride?.trim()?.takeIf { it.isNotBlank() } ?: "v$version"
        val directUrl = "https://github.com/$REPO_SLUG/releases/download/$tag/$apkFileName"
        return AppReleaseInfo(
            tagName = tag,
            versionName = version,
            apkFileName = apkFileName,
            directDownloadUrl = directUrl,
            mirrorDownloadUrl = buildMirrorUrl(directUrl),
            mirrorDownloadUrls = buildMirrorUrls(directUrl),
            expectedSha256 = sha256,
            sizeBytes = -1L,
            releaseNotes = releaseNotes.trim(),
            releasePageUrl = "https://github.com/$REPO_SLUG/releases/tag/$tag",
            usedMirrorForCheck = true
        )
    }

    private enum class NoteLang { ZH, ZH_HANT, EN, JA, TR, VI, KO, PT_BR, RU, ES, DE, FR, ID, TH, IT, PL, AR, UK, HE, MS }

    private fun detectSectionHeadingLang(
        trimmedLine: String,
        includeFallbackEnglishKeywords: Boolean
    ): NoteLang? {
        val headingMatch = headingRegex.matchEntire(trimmedLine) ?: return null
        val title = headingMatch.groupValues[1].trim()
        val lower = title.lowercase(java.util.Locale.ROOT)
        return when {
            title.contains("🇯🇵") ||
                title.contains("日本語") ||
                title.contains("リリースノート") ||
                lower.contains("japanese") -> NoteLang.JA
            title.contains("🇹🇷") ||
                title.contains("Türkçe") ||
                title.contains("Sürüm Notları") ||
                title.contains("Yenilikler") ||
                lower.contains("turkish") ||
                lower.contains("türkçe") -> NoteLang.TR
            title.contains("🇻🇳") ||
                lower.contains("tiếng việt") ||
                lower.contains("ghi chú phát hành") ||
                lower.contains("vietnamese") -> NoteLang.VI
            title.contains("🇰🇷") ||
                title.contains("한국어") ||
                title.contains("릴리스 노트") ||
                lower.contains("korean") -> NoteLang.KO
            title.contains("🇧🇷") ||
                lower.contains("português") ||
                lower.contains("notas da versão") ||
                lower.contains("portuguese") -> NoteLang.PT_BR
            title.contains("🇷🇺") ||
                lower.contains("русский") ||
                lower.contains("что нового") ||
                lower.contains("примечания к выпуску") ||
                lower.contains("russian") -> NoteLang.RU
            title.contains("🇪🇸") ||
                lower.contains("español") ||
                lower.contains("notas de la versión") ||
                lower.contains("novedades") ||
                lower.contains("spanish") -> NoteLang.ES
            title.contains("🇩🇪") ||
                lower.contains("deutsch") ||
                lower.contains("versionshinweise") ||
                lower.contains("neuerungen") ||
                lower.contains("german") -> NoteLang.DE
            title.contains("🇫🇷") ||
                lower.contains("français") ||
                lower.contains("francais") ||
                lower.contains("notes de version") ||
                lower.contains("nouveautés") ||
                lower.contains("french") -> NoteLang.FR
            title.contains("🇮🇩") ||
                lower.contains("bahasa indonesia") ||
                lower.contains("catatan rilis") ||
                lower.contains("indonesian") -> NoteLang.ID
            title.contains("🇹🇭") ||
                title.contains("ภาษาไทย") ||
                title.contains("บันทึกประจำรุ่น") ||
                title.contains("มีอะไรใหม่") ||
                lower.contains("thai") -> NoteLang.TH
            title.contains("🇮🇹") ||
                lower.contains("italiano") ||
                lower.contains("note di rilascio") ||
                lower.contains("novità") ||
                lower.contains("italian") -> NoteLang.IT
            title.contains("🇵🇱") ||
                lower.contains("polski") ||
                lower.contains("informacje o wydaniu") ||
                lower.contains("co nowego") ||
                lower.contains("polish") -> NoteLang.PL
            title.contains("🇸🇦") ||
                title.contains("العربية") ||
                title.contains("ملاحظات الإصدار") ||
                title.contains("الجديد في هذا الإصدار") ||
                lower.contains("arabic") -> NoteLang.AR
            title.contains("🇺🇦") ||
                lower.contains("українська") ||
                lower.contains("що нового") ||
                lower.contains("примітки до випуску") ||
                lower.contains("ukrainian") -> NoteLang.UK
            title.contains("🇮🇱") ||
                title.contains("עברית") ||
                title.contains("מה חדש") ||
                title.contains("הערות שחרור") ||
                lower.contains("hebrew") -> NoteLang.HE
            title.contains("🇲🇾") ||
                lower.contains("bahasa melayu") ||
                lower.contains("nota keluaran") ||
                lower.contains("apa yang baharu") ||
                lower.contains("malay") -> NoteLang.MS
            title.contains("🇹🇼") ||
                title.contains("🇭🇰") ||
                title.contains("繁體中文") ||
                title.contains("正體中文") ||
                lower.contains("zh-hant") ||
                lower.contains("traditional chinese") -> NoteLang.ZH_HANT
            title.contains("🇨🇳") ||
                title.contains("简体中文") ||
                title.contains("中文") ||
                title.contains("更新说明") ||
                title.contains("更新日志") ||
                title.contains("新增更新") -> NoteLang.ZH
            title.contains("🇺🇸") ||
                title.contains("🇬🇧") ||
                lower.contains("english") ||
                lower.contains("release notes") ||
                lower.contains("what's new") -> NoteLang.EN
            includeFallbackEnglishKeywords && lower.contains("highlights") -> NoteLang.EN
            else -> null
        }
    }

    private fun splitLanguageSections(
        lines: List<String>,
        includeFallbackEnglishKeywords: Boolean
    ): Pair<List<String>, Map<NoteLang, List<String>>> {
        val preamble = mutableListOf<String>()
        val sections = LinkedHashMap<NoteLang, MutableList<String>>()
        var currentLang: NoteLang? = null

        for (line in lines) {
            val detected = detectSectionHeadingLang(line.trim(), includeFallbackEnglishKeywords)
            if (detected != null) {
                currentLang = detected
                sections.getOrPut(detected) { mutableListOf() }
                continue
            }
            if (currentLang == null) {
                preamble.add(line)
            } else {
                sections.getOrPut(currentLang) { mutableListOf() }.add(line)
            }
        }
        return preamble to sections
    }

    private fun cleanNoteLine(rawLine: String): String {
        val trimmed = rawLine.trim()
        if (trimmed.isBlank() ||
            horizontalRuleRegex.matches(trimmed) ||
            trimmed.startsWith("<!--") ||
            trimmed.startsWith("![")
        ) {
            return ""
        }

        val withoutQuote = blockquotePrefixRegex.replace(trimmed, "").trim()
        if (withoutQuote.isBlank() || horizontalRuleRegex.matches(withoutQuote)) {
            return ""
        }

        val isNestedBullet = !trimmed.startsWith(">") && nestedBulletRegex.matches(rawLine)
        val normalizedStructure = when {
            isNestedBullet -> {
                val content = nestedBulletRegex.matchEntire(rawLine)?.groupValues?.getOrNull(2).orEmpty().trim()
                "  · $content"
            }
            topBulletRegex.matches(withoutQuote) -> {
                val content = topBulletRegex.matchEntire(withoutQuote)?.groupValues?.getOrNull(1).orEmpty().trim()
                "• $content"
            }
            else -> anyHeadingPrefixRegex.replace(withoutQuote, "")
        }

        return markdownLinkRegex.replace(normalizedStructure, "$1")
            .replace("**", "")
            .replace("`", "")
            .trimEnd()
    }

    /**
     * Extracts a clean, concise mobile-friendly release note snippet in the user's selected language.
     * Supports bilingual (Chinese + English) and trilingual (Chinese + English + Japanese) notes
     * including releases with a top multilingual banner preamble:
     * - Chinese users see only the Chinese section;
     * - Japanese users see only the Japanese section (falling back to English if absent);
     * - English/other users see only the English section.
     */
    fun formatReleaseNotes(
        raw: String,
        preferChinese: Boolean,
        maxLines: Int = 60,
        preferJapanese: Boolean = false,
        preferTraditionalChinese: Boolean = false,
        preferTurkish: Boolean = false,
        preferVietnamese: Boolean = false,
        preferKorean: Boolean = false,
        preferPortugueseBR: Boolean = false,
        preferRussian: Boolean = false,
        preferSpanish: Boolean = false,
        preferGerman: Boolean = false,
        preferFrench: Boolean = false,
        preferIndonesian: Boolean = false,
        preferThai: Boolean = false,
        preferItalian: Boolean = false,
        preferPolish: Boolean = false,
        preferArabic: Boolean = false,
        preferUkrainian: Boolean = false,
        preferHebrew: Boolean = false,
        preferMalay: Boolean = false
    ): String {
        val normalized = raw.replace("\r\n", "\n").replace('\r', '\n').trim()
        if (normalized.isBlank()) return ""

        val allLines = normalized.split('\n')
        var (preamble, sections) = splitLanguageSections(allLines, includeFallbackEnglishKeywords = false)
        if (NoteLang.EN !in sections) {
            val retry = splitLanguageSections(allLines, includeFallbackEnglishKeywords = true)
            if (NoteLang.EN in retry.second) {
                preamble = retry.first
                sections = retry.second
            }
        }

        val nonEmptySections = sections.filterValues { lines ->
            lines.any { cleanNoteLine(it).isNotBlank() }
        }
        val hasUsablePreamble = preamble.any { cleanNoteLine(it).isNotBlank() }
        val hasOtherForeignSection = NoteLang.EN in nonEmptySections ||
            NoteLang.JA in nonEmptySections ||
            NoteLang.TR in nonEmptySections ||
            NoteLang.VI in nonEmptySections ||
            NoteLang.KO in nonEmptySections ||
            NoteLang.PT_BR in nonEmptySections ||
            NoteLang.RU in nonEmptySections ||
            NoteLang.ES in nonEmptySections ||
            NoteLang.DE in nonEmptySections ||
            NoteLang.FR in nonEmptySections ||
            NoteLang.ID in nonEmptySections ||
            NoteLang.TH in nonEmptySections ||
            NoteLang.IT in nonEmptySections ||
            NoteLang.PL in nonEmptySections ||
            NoteLang.AR in nonEmptySections ||
            NoteLang.UK in nonEmptySections ||
            NoteLang.HE in nonEmptySections ||
            NoteLang.MS in nonEmptySections

        val targetLines: List<String> = when {
            preferTraditionalChinese -> {
                nonEmptySections[NoteLang.ZH_HANT]
                    ?: nonEmptySections[NoteLang.ZH]
                    ?: if (hasUsablePreamble && hasOtherForeignSection) {
                        preamble
                    } else {
                        nonEmptySections[NoteLang.EN]
                            ?: nonEmptySections.values.firstOrNull()
                            ?: allLines
                    }
            }
            preferChinese -> {
                nonEmptySections[NoteLang.ZH]
                    ?: nonEmptySections[NoteLang.ZH_HANT]
                    ?: if (hasUsablePreamble && hasOtherForeignSection) {
                        preamble
                    } else {
                        nonEmptySections[NoteLang.EN]
                            ?: nonEmptySections.values.firstOrNull()
                            ?: allLines
                    }
            }
            preferJapanese -> {
                nonEmptySections[NoteLang.JA]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferTurkish -> {
                nonEmptySections[NoteLang.TR]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferVietnamese -> {
                nonEmptySections[NoteLang.VI]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferKorean -> {
                nonEmptySections[NoteLang.KO]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferPortugueseBR -> {
                nonEmptySections[NoteLang.PT_BR]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferRussian -> {
                nonEmptySections[NoteLang.RU]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferSpanish -> {
                nonEmptySections[NoteLang.ES]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferGerman -> {
                nonEmptySections[NoteLang.DE]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferFrench -> {
                nonEmptySections[NoteLang.FR]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferIndonesian -> {
                nonEmptySections[NoteLang.ID]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferThai -> {
                nonEmptySections[NoteLang.TH]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferItalian -> {
                nonEmptySections[NoteLang.IT]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferPolish -> {
                nonEmptySections[NoteLang.PL]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferArabic -> {
                nonEmptySections[NoteLang.AR]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferUkrainian -> {
                nonEmptySections[NoteLang.UK]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferHebrew -> {
                nonEmptySections[NoteLang.HE]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            preferMalay -> {
                nonEmptySections[NoteLang.MS]
                    ?: nonEmptySections[NoteLang.EN]
                    ?: nonEmptySections.values.firstOrNull()
                    ?: allLines
            }
            else -> {
                nonEmptySections[NoteLang.EN]
                    ?: if (hasUsablePreamble && nonEmptySections.isEmpty()) {
                        preamble
                    } else {
                        nonEmptySections.values.firstOrNull()
                            ?: allLines
                    }
            }
        }

        val cleanedLines = targetLines.asSequence()
            .map(::cleanNoteLine)
            .filter { it.isNotBlank() }
            .take(maxLines)
            .toList()

        return cleanedLines.joinToString("\n")
    }
}
