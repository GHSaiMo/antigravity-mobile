import Foundation

/// Pure policy helpers for image MIME magic-byte detection, uploaded attachment cache TTL,
/// and recovery from expired/pruned host Inbox attachments (`not found in inbox`).
public enum ImageAttachmentRecoveryPolicy {
    /// Shorter than the gateway's 24-hour orphan Inbox grace window so cross-scope historical
    /// upload cache entries never reference attachments already swept by `CleanupInbox`.
    public static let uploadedImageCacheTTLMs: Int64 = 18 * 60 * 60 * 1000

    /// Returns true only when a cached upload descriptor has a valid timestamp strictly within
    /// `uploadedImageCacheTTLMs` of `nowMs` (rejects missing/zero timestamps and future skew > 5m).
    public nonisolated static func isUploadedCacheEntryFresh(
        addedAtMs: Int64?,
        nowMs: Int64 = Int64(Date().timeIntervalSince1970 * 1000)
    ) -> Bool {
        guard let ts = addedAtMs, ts > 0 else { return false }
        let age = nowMs - ts
        if age < -5 * 60 * 1000 { return false }
        return age < uploadedImageCacheTTLMs
    }

    private static let missingInboxNeedles: [String] = [
        "not found in inbox",
        "附件不存在或已过期",
        "附件不存在或已過期",
        "attachment not found or expired",
        "添付ファイルが存在しないか期限切れ",
        "вложение не найдено или устарело",
        "вкладення не знайдено або термін минув",
        "ek bulunamadı veya süresi doldu",
        "tệp đính kèm không tồn tại hoặc đã hết hạn",
        "첨부 파일이 없거나 만료되었습니다",
        "anexo não encontrado ou expirado",
        "adjunto no encontrado o expirado",
        "anhang nicht gefunden oder abgelaufen",
        "pièce jointe introuvable ou expirée",
        "lampiran tidak ditemukan atau kedaluwarsa",
        "lampiran tidak ditemui atau tamat tempoh",
        "ไม่พบไฟล์แนบหรือหมดอายุแล้ว",
        "allegato non trovato o scaduto",
        "załącznik nie istnieje lub wygasł",
        "المرفق غير موجود أو منتهي الصلاحية",
        "הקובץ המצורף לא נמצא או פג תוקפו",
    ]

    /// Detects gateway errors indicating a cached attachment ID is missing or expired in host Inbox.
    public nonisolated static func isMissingInboxAttachmentMessage(_ raw: String) -> Bool {
        let lower = raw.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard !lower.isEmpty else { return false }
        return missingInboxNeedles.contains(where: { lower.contains($0) })
    }

    /// Extracts 16-hex-character attachment IDs mentioned in a missing-inbox error message.
    public nonisolated static func extractMissingAttachmentIDs(from raw: String) -> Set<String> {
        guard isMissingInboxAttachmentMessage(raw) else { return [] }
        let lower = raw.lowercased()
        var found: Set<String> = []
        let chars = Array(lower)
        var i = 0
        while i < chars.count {
            if isHex(chars[i]) {
                let start = i
                while i < chars.count && isHex(chars[i]) {
                    i += 1
                }
                if i - start == 16 {
                    let prevBoundary = (start == 0) || !isWordChar(chars[start - 1])
                    let nextBoundary = (i == chars.count) || !isWordChar(chars[i])
                    if prevBoundary && nextBoundary {
                        found.insert(String(chars[start..<i]))
                    }
                }
            } else {
                i += 1
            }
        }
        return found
    }

    private nonisolated static func isHex(_ c: Character) -> Bool {
        guard let ascii = c.asciiValue else { return false }
        return (ascii >= 48 && ascii <= 57) || (ascii >= 97 && ascii <= 102)
    }

    private nonisolated static func isWordChar(_ c: Character) -> Bool {
        guard let ascii = c.asciiValue else { return false }
        return (ascii >= 48 && ascii <= 57)
            || (ascii >= 97 && ascii <= 122)
            || ascii == 95
    }

    /// Sniffs actual image format from file magic bytes so uploads and inline `media[]` payloads
    /// never mislabel PNG/WebP/GIF/HEIC bytes as `image/jpeg`.
    public nonisolated static func detectImageMimeAndExtension(for data: Data) -> (mimeType: String, fileExtension: String) {
        let count = data.count
        guard count >= 4 else { return ("image/jpeg", "jpg") }
        let b = [UInt8](data.prefix(12))

        // PNG: 89 50 4E 47 0D 0A 1A 0A
        if count >= 8,
           b[0] == 0x89, b[1] == 0x50, b[2] == 0x4E, b[3] == 0x47,
           b[4] == 0x0D, b[5] == 0x0A, b[6] == 0x1A, b[7] == 0x0A {
            return ("image/png", "png")
        }
        // JPEG: FF D8 FF
        if b[0] == 0xFF, b[1] == 0xD8, b[2] == 0xFF {
            return ("image/jpeg", "jpg")
        }
        // GIF87a / GIF89a
        if count >= 6,
           b[0] == 0x47, b[1] == 0x49, b[2] == 0x46, b[3] == 0x38,
           (b[4] == 0x37 || b[4] == 0x39), b[5] == 0x61 {
            return ("image/gif", "gif")
        }
        // RIFF....WEBP
        if count >= 12,
           b[0] == 0x52, b[1] == 0x49, b[2] == 0x46, b[3] == 0x46,
           b[8] == 0x57, b[9] == 0x45, b[10] == 0x42, b[11] == 0x50 {
            return ("image/webp", "webp")
        }
        // BMP: "BM"
        if b[0] == 0x42, b[1] == 0x4D {
            return ("image/bmp", "bmp")
        }
        // ISO BMFF (HEIC / HEIF / AVIF): bytes 4..7 == "ftyp"
        if count >= 12,
           b[4] == 0x66, b[5] == 0x74, b[6] == 0x79, b[7] == 0x70 {
            let brand = String(bytes: b[8..<12], encoding: .ascii)?.lowercased() ?? ""
            if brand == "avif" || brand == "avis" {
                return ("image/avif", "avif")
            }
            return ("image/heic", "heic")
        }
        return ("image/jpeg", "jpg")
    }
}
