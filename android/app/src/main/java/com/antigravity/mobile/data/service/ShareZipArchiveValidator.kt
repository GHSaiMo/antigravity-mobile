package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.loc
import java.io.BufferedInputStream
import java.io.File
import java.io.FileInputStream
import java.nio.charset.StandardCharsets
import java.util.zip.ZipEntry
import java.util.zip.ZipException
import java.util.zip.ZipInputStream

/**
 * Hardened ZIP archive inspector for external Android share intents (including WeChat forwarded
 * chat-history `.zip` archives).
 *
 * Validates archive integrity, zip-slip entry path containment, entry-count caps, total
 * decompressed size caps, and extreme compression ratios (zip bombs) before allowing a shared
 * `.zip` file to remain staged in [ShareInbox]. Also inspects root text entries to detect WeChat
 * chat archives even when Android share sheets strip or rename the Chinese filename.
 */
object ShareZipArchiveValidator {
    const val MAX_ZIP_ENTRIES = 512
    const val MAX_ZIP_UNCOMPRESSED_BYTES = 256L * 1024L * 1024L // 256 MiB
    const val MAX_SINGLE_ENTRY_UNCOMPRESSED_BYTES = 128L * 1024L * 1024L // 128 MiB
    const val MAX_COMPRESSION_RATIO = 100.0
    private const val RATIO_CHECK_MIN_UNCOMPRESSED_BYTES = 1L * 1024L * 1024L // 1 MiB
    private const val TEXT_SNIFF_BYTES = 16 * 1024

    private val DRIVE_PREFIX_REGEX = Regex("""^[A-Za-z]:""")
    private val WECHAT_TIMESTAMP_LINE_REGEX = Regex("""\b20\d{2}[-/]\d{1,2}[-/]\d{1,2}\s+\d{1,2}:\d{2}(:\d{2})?\b""")
    private val MEDIA_EXTENSIONS = setOf(
        "jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif",
        "mp4", "mov", "m4v", "webm", "avi", "mkv",
        "mp3", "m4a", "wav", "aac", "amr", "silk", "ogg", "opus",
        "pdf", "doc", "docx", "xls", "xlsx", "ppt", "pptx"
    )

    sealed class InspectionResult {
        data class Valid(
            val entryCount: Int,
            val textEntryCount: Int,
            val mediaEntryCount: Int,
            val totalUncompressedBytes: Long,
            val isWeChatChatArchive: Boolean
        ) : InspectionResult()

        data class Rejected(val reason: String) : InspectionResult()
    }

    /** Pure zip-slip path validator checking traversal segments, absolute paths, drive prefixes, and NUL bytes. */
    fun isSafeEntryPath(rawName: String?): Boolean {
        if (rawName.isNullOrBlank()) return false
        if (rawName.indexOf('\u0000') >= 0) return false
        if (rawName.startsWith("/") || rawName.startsWith("\\")) return false
        if (DRIVE_PREFIX_REGEX.containsMatchIn(rawName)) return false
        val normalized = rawName.replace('\\', '/')
        val segments = normalized.split('/')
        for (seg in segments) {
            if (seg == "..") return false
        }
        return true
    }

    /** Pure content heuristic for WeChat exported chat log text inside a `.zip` archive. */
    fun looksLikeWeChatChatText(sample: String): Boolean {
        if (sample.isBlank()) return false
        val hasTimestamp = WECHAT_TIMESTAMP_LINE_REGEX.containsMatchIn(sample)
        if (!hasTimestamp) return false
        if (sample.contains("聊天记录") || sample.contains("————") || sample.contains("--------")) {
            return true
        }
        val tsMatches = WECHAT_TIMESTAMP_LINE_REGEX.findAll(sample).take(2).count()
        return tsMatches >= 2
    }

    fun isZipMimeType(mime: String?): Boolean {
        val clean = mime?.trim()?.lowercase().orEmpty()
        return clean == "application/zip" ||
            clean == "application/x-zip-compressed" ||
            clean == "application/x-zip" ||
            clean == "multipart/x-zip"
    }

    internal fun exceedsCompressionRatio(uncompressedBytes: Long, compressedBytes: Long): Boolean {
        if (compressedBytes <= 0L || uncompressedBytes < RATIO_CHECK_MIN_UNCOMPRESSED_BYTES) return false
        return (uncompressedBytes.toDouble() / compressedBytes.toDouble()) > MAX_COMPRESSION_RATIO
    }

    fun inspect(file: File, displayName: String = file.name): InspectionResult {
        if (!file.exists() || !file.isFile || file.length() <= 0L) {
            return InspectionResult.Rejected("压缩包为空或无法读取：%s".loc(displayName))
        }
        val archiveBytes = file.length()
        var entryCount = 0
        var textEntryCount = 0
        var mediaEntryCount = 0
        var totalUncompressed = 0L
        var weChatDetected = FileIconResolver.isWeChatChatArchive(displayName)
        val buffer = ByteArray(8 * 1024)

        return try {
            ZipInputStream(BufferedInputStream(FileInputStream(file))).use { zis ->
                while (true) {
                    val entry: ZipEntry = zis.nextEntry ?: break
                    val entryName = entry.name
                    if (!isSafeEntryPath(entryName)) {
                        return InspectionResult.Rejected("压缩包包含不安全路径，已拦截：%s".loc(displayName))
                    }
                    entryCount++
                    if (entryCount > MAX_ZIP_ENTRIES) {
                        return InspectionResult.Rejected("压缩包内文件数超过上限（%1\$d）：%2\$s".loc(MAX_ZIP_ENTRIES, displayName))
                    }
                    if (entry.isDirectory) {
                        zis.closeEntry()
                        continue
                    }

                    val normalizedName = entryName.replace('\\', '/')
                    val lowerName = normalizedName.lowercase()
                    val ext = lowerName.substringAfterLast('.', "")
                    val isText = ext == "txt"
                    if (isText) textEntryCount++
                    if (ext in MEDIA_EXTENSIONS) mediaEntryCount++

                    var entryBytes = 0L
                    val sniffBuf = if (isText && !weChatDetected) java.io.ByteArrayOutputStream() else null
                    while (true) {
                        val read = zis.read(buffer)
                        if (read <= 0) break
                        entryBytes += read
                        totalUncompressed += read
                        if (sniffBuf != null && sniffBuf.size() < TEXT_SNIFF_BYTES) {
                            val remain = TEXT_SNIFF_BYTES - sniffBuf.size()
                            sniffBuf.write(buffer, 0, minOf(read, remain))
                        }
                        if (entryBytes > MAX_SINGLE_ENTRY_UNCOMPRESSED_BYTES || totalUncompressed > MAX_ZIP_UNCOMPRESSED_BYTES) {
                            return InspectionResult.Rejected("压缩包解压体积超过安全上限，已拦截：%s".loc(displayName))
                        }
                        if (exceedsCompressionRatio(totalUncompressed, archiveBytes)) {
                            return InspectionResult.Rejected("压缩包压缩率异常，已拦截：%s".loc(displayName))
                        }
                    }

                    if (exceedsCompressionRatio(entryBytes, entry.compressedSize)) {
                        return InspectionResult.Rejected("压缩包压缩率异常，已拦截：%s".loc(displayName))
                    }

                    if (sniffBuf != null && sniffBuf.size() > 0) {
                        val sampleText = String(sniffBuf.toByteArray(), StandardCharsets.UTF_8)
                        if (looksLikeWeChatChatText(sampleText)) {
                            weChatDetected = true
                        }
                    }
                    zis.closeEntry()
                }
            }
            if (entryCount == 0) {
                InspectionResult.Rejected("压缩包为空或格式不受支持：%s".loc(displayName))
            } else {
                InspectionResult.Valid(
                    entryCount = entryCount,
                    textEntryCount = textEntryCount,
                    mediaEntryCount = mediaEntryCount,
                    totalUncompressedBytes = totalUncompressed,
                    isWeChatChatArchive = weChatDetected
                )
            }
        } catch (_: ZipException) {
            InspectionResult.Rejected("压缩包已损坏或格式无效：%s".loc(displayName))
        } catch (_: Exception) {
            InspectionResult.Rejected("无法解析压缩包：%s".loc(displayName))
        }
    }
}
