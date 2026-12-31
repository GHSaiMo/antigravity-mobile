package com.antigravity.mobile.data.service

import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.ui.util.loc
import java.util.Locale

/**
 * Client-side mirror of the gateway's attachment rules (internal/proxy/attachments.go), so that
 * obviously unsupported files are rejected before any bytes are uploaded. The gateway remains the
 * source of truth.
 */
object AttachmentRules {
    const val MAX_FILE_BYTES: Long = 50L * 1024 * 1024
    const val MAX_MEDIA_FILE_BYTES: Long = 200L * 1024 * 1024
    const val MAX_RELAY_MEDIA_FILE_BYTES: Long = 64L * 1024 * 1024
    const val DEFAULT_MAX_UPLOAD_MB: Int = 200
    const val MIN_MAX_UPLOAD_MB: Int = 10
    const val MAX_CONFIGURABLE_UPLOAD_MB: Int = 4096
    const val MAX_FILES_PER_MESSAGE = 24
    const val MAX_TOTAL_BYTES: Long = 100L * 1024 * 1024
    const val MAX_MEDIA_TOTAL_BYTES: Long = 400L * 1024 * 1024
    const val BLOCK_HEADER = "📎 附件（已上传到本机，可直接读取）："

    @Volatile
    var configuredMaxUploadMB: Int = DEFAULT_MAX_UPLOAD_MB
        private set

    fun normalizeMaxUploadMB(raw: Int): Int =
        if (raw <= 0) DEFAULT_MAX_UPLOAD_MB else raw.coerceIn(MIN_MAX_UPLOAD_MB, MAX_CONFIGURABLE_UPLOAD_MB)

    fun setConfiguredMaxUploadMB(raw: Int): Int {
        val norm = normalizeMaxUploadMB(raw)
        configuredMaxUploadMB = norm
        return norm
    }

    fun configuredMaxUploadBytes(): Long = configuredMaxUploadMB.toLong() * 1024L * 1024L

    fun localizedBlockHeader(): String = BLOCK_HEADER.loc

    private val knownBlockHeaders: List<String> = listOf(
        BLOCK_HEADER,
        "📎 附件（已上傳至本機，可直接讀取）：",
        "📎 Attachments (uploaded locally, ready to read):",
        "📎 添付ファイル（ローカルにアップロード済み・読み取り可能）：",
        "📎 Ekler (yerel olarak yüklendi, okunmaya hazır):",
        "📎 Tệp đính kèm (đã tải lên máy cục bộ, sẵn sàng đọc):",
        "📎 첨부 파일 (로컬에 업로드됨, 바로 읽기 가능):",
        "📎 Anexos (enviados localmente, prontos para leitura):",
        "📎 Вложения (загружены локально, готовы к чтению):",
        "📎 Adjuntos (subidos localmente, listos para leer):",
        "📎 Anhänge (lokal hochgeladen, bereit zum Lesen):",
        "📎 Pièces jointes (importées localement, prêtes à lire) :",
        "📎 Lampiran (diunggah secara lokal, siap dibaca):",
        "📎 ไฟล์แนบ (อัปโหลดไว้ในเครื่องแล้ว พร้อมอ่าน):",
        "📎 Allegati (caricati localmente, pronti per la lettura):",
        "📎 Załączniki (przesłane lokalnie, gotowe do odczytu):",
        "📎 المرفقات (تم رفعها محلياً وجاهزة للقراءة):",
        "📎 Вкладення (завантажено локально, готові до читання):",
        "📎 קבצים מצורפים (הועלו מקומית ומוכנים לקריאה):",
        "📎 Lampiran (dimuat naik secara tempatan, sedia dibaca):"
    )

    private val structuralHeaderRegex = Regex(
        """^(📎 [^\r\n]{2,120}[:：])\r?\n-\s+.+?\s+\([^,()]*,\s*[^()]+\)\s*$""",
        setOf(RegexOption.MULTILINE)
    )

    fun hasAttachmentBlock(text: String): Boolean = findLastHeaderRange(text) != null

    private fun findLastHeaderRange(text: String): IntRange? {
        var bestStart = -1
        var bestEnd = -1
        val current = localizedBlockHeader()
        for (h in listOf(current) + knownBlockHeaders) {
            val idx = text.lastIndexOf(h)
            if (idx > bestStart || (idx == bestStart && idx >= 0 && idx + h.length > bestEnd)) {
                bestStart = idx
                bestEnd = idx + h.length
            }
        }
        val structMatch = structuralHeaderRegex.findAll(text).lastOrNull()
        val g1 = structMatch?.groups?.get(1)
        if (g1 != null && g1.range.first > bestStart) {
            bestStart = g1.range.first
            bestEnd = g1.range.last + 1
        }
        return if (bestStart >= 0) bestStart until bestEnd else null
    }

    private val videoExtensions: Set<String> = setOf(
        "mp4", "mov", "m4v", "webm", "mkv", "avi", "flv", "wmv", "3gp"
    )

    /** Standard displayable raster image extensions safe for gallery storage, vision pipelines, and IM image sharing. */
    val RASTER_IMAGE_EXTENSIONS: Set<String> = setOf(
        "png", "jpg", "jpeg", "webp", "gif", "bmp", "heic", "heif", "avif"
    )

    /** Standard displayable raster image MIME types (excludes CAD/vector/design `image/` types such as image/vnd.dwg, image/vnd.dxf, image/svg+xml, image/vnd.adobe.photoshop). */
    val RASTER_IMAGE_MIME_TYPES: Set<String> = setOf(
        "image/png", "image/jpeg", "image/jpg", "image/webp", "image/gif",
        "image/bmp", "image/x-ms-bmp", "image/heic", "image/heif", "image/avif"
    )

    /** Known non-raster extensions whose system/IANA MIME type starts with `image/` or overlaps with graphics/CAD tools. */
    val NON_RASTER_IMAGE_EXTENSIONS: Set<String> = setOf(
        "dwg", "dxf", "svg", "svgz", "psd", "ai", "eps", "tif", "tiff", "ico", "cur",
        "dng", "cr2", "cr3", "nef", "arw", "orf", "rw2", "raf"
    )

    internal fun normalizeBaseMime(mimeType: String?): String =
        mimeType?.substringBefore(';')?.trim()?.lowercase(Locale.ROOT).orEmpty()

    internal fun extractLowerExtension(fileName: String?): String {
        val base = fileName?.trim()
            ?.substringAfterLast('/')
            ?.substringAfterLast('\\')
            .orEmpty()
        val dot = base.lastIndexOf('.')
        return if (dot > 0 && dot < base.length - 1) {
            base.substring(dot + 1).lowercase(Locale.ROOT)
        } else {
            ""
        }
    }

    /**
     * Returns true ONLY for standard displayable raster images (PNG/JPEG/WebP/GIF/BMP/HEIC/HEIF/AVIF).
     * Non-raster formats whose IANA/Android MIME starts with `image/` (such as `.dwg` -> `image/vnd.dwg`,
     * `.dxf` -> `image/vnd.dxf`, `.svg` -> `image/svg+xml`, `.psd` -> `image/vnd.adobe.photoshop`) return false.
     */
    fun isRasterImage(mimeType: String?, fileName: String? = null): Boolean {
        val ext = extractLowerExtension(fileName)
        if (ext in NON_RASTER_IMAGE_EXTENSIONS) return false
        if (ext in RASTER_IMAGE_EXTENSIONS) return true
        val baseMime = normalizeBaseMime(mimeType)
        return baseMime in RASTER_IMAGE_MIME_TYPES
    }

    /** Returns true when [mimeType] starts with `image/` yet represents a non-raster format (e.g. DWG/DXF/SVG/PSD). */
    internal fun isNonRasterImageMime(mimeType: String?, fileName: String? = null): Boolean {
        val baseMime = normalizeBaseMime(mimeType)
        return baseMime.startsWith("image/") && !isRasterImage(baseMime, fileName)
    }

    private val largeMediaExtensions: Set<String> = setOf(
        "mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf"
    ) + videoExtensions

    fun isVideoName(name: String): Boolean =
        videoExtensions.contains(name.substringAfterLast('.', "").lowercase())

    fun isVideoMime(mime: String?): Boolean =
        mime?.trim()?.lowercase()?.startsWith("video/") == true

    fun isLargeMediaName(name: String): Boolean =
        largeMediaExtensions.contains(name.substringAfterLast('.', "").lowercase())

    fun maxFileBytesFor(name: String, isRelay: Boolean): Long {
        val directCap = configuredMaxUploadBytes()
        return if (isRelay) minOf(directCap, MAX_RELAY_MEDIA_FILE_BYTES) else directCap
    }

    sealed class ValidationOutcome {
        data object Allowed : ValidationOutcome()
        data class OversizedVideo(val maxBytes: Long, val isRelay: Boolean) : ValidationOutcome()
        data class Rejected(val reason: String) : ValidationOutcome()
    }

    private val allowedExtensions: Set<String> = setOf(
        // documents
        "doc", "docx", "dot", "dotx", "rtf", "odt", "pages", "pdf", "md", "markdown", "rmd", "rmarkdown", "txt", "log", "epub",
        // spreadsheets
        "xls", "xlsx", "xlsm", "csv", "tsv", "ods", "numbers",
        // presentations
        "ppt", "pptx", "pps", "ppsx", "odp", "key",
        // audio & video
        "mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf",
        "mp4", "mov", "m4v", "webm", "mkv", "avi", "flv", "wmv", "3gp",
        // archives
        "zip", "tar", "gz", "tgz", "7z",
        // source & config
        "py", "js", "mjs", "cjs", "ts", "tsx", "jsx", "go", "rs", "java", "kt", "kts", "swift", "m", "mm",
        "c", "cc", "cpp", "cxx", "h", "hpp", "cs", "rb", "php", "lua", "dart", "scala", "r", "pl",
        "sh", "bash", "zsh", "bat", "ps1", "sql", "vue", "svelte", "gradle", "proto",
        "json", "jsonl", "yaml", "yml", "toml", "ini", "cfg", "conf", "xml", "html", "htm", "css", "scss",
        "less", "ipynb", "dockerfile", "makefile"
    )

    fun isAllowedName(name: String): Boolean = true

    /** Returns structured validation outcome so oversized videos can offer compression before rejecting. */
    fun checkFile(
        name: String,
        size: Long,
        existing: List<AttachmentFile>,
        isRelay: Boolean = false,
        mimeType: String? = null
    ): ValidationOutcome {
        if (name.isBlank()) return ValidationOutcome.Rejected("文件名无效".loc)
        if (size <= 0) return ValidationOutcome.Rejected("文件为空：%s".loc(name))
        if (existing.size >= MAX_FILES_PER_MESSAGE) {
            return ValidationOutcome.Rejected("一条消息最多附带 %d 个文件".loc(MAX_FILES_PER_MESSAGE))
        }
        val isVideo = isVideoName(name) || isVideoMime(mimeType)
        val effectiveLargeMedia = isLargeMediaName(name) || isVideo
        val directCap = configuredMaxUploadBytes()
        val fileCap = if (isRelay) minOf(directCap, MAX_RELAY_MEDIA_FILE_BYTES) else directCap
        val relayCapped = isRelay && directCap > fileCap
        if (size > fileCap) {
            if (isVideo) {
                return ValidationOutcome.OversizedVideo(maxBytes = fileCap, isRelay = isRelay)
            }
            val limitMB = fileCap / 1024 / 1024
            val msg = if (relayCapped) {
                "当前通过中继连接，单文件上限 %1\$dMB（局域网直连最高 %2\$dMB）：%3\$s".loc(limitMB, configuredMaxUploadMB, name)
            } else {
                "文件超过 %1\$dMB：%2\$s".loc(limitMB, name)
            }
            return ValidationOutcome.Rejected(msg)
        }
        val hasMedia = effectiveLargeMedia || existing.any { isLargeMediaName(it.name) }
        val totalCap = maxOf(if (hasMedia) MAX_MEDIA_TOTAL_BYTES else MAX_TOTAL_BYTES, directCap * 2L)
        if (existing.sumOf { it.size } + size > totalCap) {
            if (isVideo) {
                val remainingTotal = (totalCap - existing.sumOf { it.size }).coerceAtMost(fileCap)
                if (remainingTotal >= 4L * 1024 * 1024) {
                    return ValidationOutcome.OversizedVideo(maxBytes = remainingTotal, isRelay = isRelay)
                }
            }
            return ValidationOutcome.Rejected("附件总大小超过 %dMB".loc(totalCap / 1024 / 1024))
        }
        return ValidationOutcome.Allowed
    }

    /** Returns a user-facing rejection reason, or null when the file may be attached. */
    fun validate(
        name: String,
        size: Long,
        existing: List<AttachmentFile>,
        isRelay: Boolean = false
    ): String? {
        return when (val outcome = checkFile(name, size, existing, isRelay)) {
            is ValidationOutcome.Allowed -> null
            is ValidationOutcome.Rejected -> outcome.reason
            is ValidationOutcome.OversizedVideo -> {
                val limitMB = outcome.maxBytes / 1024 / 1024
                if (outcome.isRelay && configuredMaxUploadMB > limitMB.toInt()) {
                    "当前通过中继连接，单文件上限 %1\$dMB（局域网直连最高 %2\$dMB）：%3\$s".loc(limitMB, configuredMaxUploadMB, name)
                } else {
                    "文件超过 %1\$dMB：%2\$s".loc(limitMB, name)
                }
            }
        }
    }

    /** Same text the gateway appends to the user's message, used for optimistic bubbles. */
    fun formatBlock(files: List<AttachmentFile>): String {
        val lines = files.mapNotNull { it.line?.takeIf { l -> l.isNotBlank() } }
        if (lines.isEmpty()) return ""
        return localizedBlockHeader() + "\n" + lines.joinToString("\n")
    }

    fun appendBlock(text: String, files: List<AttachmentFile>): String {
        val block = formatBlock(files)
        if (block.isEmpty()) return text
        return if (text.isBlank()) block else text.trimEnd('\n') + "\n\n" + block
    }

    data class ParsedFile(val path: String, val name: String, val ext: String, val sizeLabel: String)

    private val lineRegex = Regex("""^- (.+) \(([^,()]*), ([^()]+)\)$""")

    /**
     * Splits a user message into its body text and the attachment lines the gateway appended.
     * Returns the original text with no files when no attachment block is present.
     */
    fun parseBlock(text: String): Pair<String, List<ParsedFile>> {
        val headerRange = findLastHeaderRange(text) ?: return text to emptyList()
        val idx = headerRange.first
        val tail = text.substring(headerRange.last + 1).trim('\n', '\r')
        val files = tail.lines().mapNotNull { raw ->
            val m = lineRegex.matchEntire(raw.trim()) ?: return@mapNotNull null
            val path = m.groupValues[1]
            val rawSize = m.groupValues[3]
            val localizedSize = if (rawSize == "已上传") "已上传".loc else rawSize
            ParsedFile(
                path = path,
                name = path.substringAfterLast('/').substringAfterLast('\\').let { n ->
                    // strip "<id16>-" prefix the gateway adds to avoid collisions
                    if (n.length > 17 && n[16] == '-' && n.take(16).all { it in '0'..'9' || it in 'a'..'f' }) n.substring(17) else n
                },
                ext = m.groupValues[2],
                sizeLabel = localizedSize
            )
        }
        if (files.isEmpty()) return text to emptyList()
        return text.substring(0, idx).trimEnd() to files
    }
}
