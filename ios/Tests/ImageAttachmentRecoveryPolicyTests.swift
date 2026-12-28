import Foundation

private func assertTrue(_ cond: Bool, _ msg: String) {
    if !cond {
        fputs("FAIL: \(msg)\n", stderr)
        exit(1)
    }
}

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ msg: String) {
    if actual != expected {
        fputs("FAIL: \(msg) (actual=\(actual), expected=\(expected))\n", stderr)
        exit(1)
    }
}

@main
struct ImageAttachmentRecoveryPolicyTests {
    static func main() {
        testUploadedCacheTTL()
        testMissingInboxDetectionAndIDExtraction()
        testMagicByteMimeAndExtensionDetection()
        print("OK: ImageAttachmentRecoveryPolicyTests passed")
    }

    static func testUploadedCacheTTL() {
        let nowMs: Int64 = 1_766_900_000_000
        let oneHourAgo = nowMs - 3_600_000
        let seventeenHoursAgo = nowMs - 17 * 3_600_000
        let nineteenHoursAgo = nowMs - 19 * 3_600_000
        let farFuture = nowMs + 10 * 60 * 1000

        assertTrue(ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: oneHourAgo, nowMs: nowMs), "1h old cache must be fresh")
        assertTrue(ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: seventeenHoursAgo, nowMs: nowMs), "17h old cache must be fresh")
        assertTrue(!ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: nineteenHoursAgo, nowMs: nowMs), "19h old cache must expire before 24h inbox orphan TTL")
        assertTrue(!ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: nil, nowMs: nowMs), "nil addedAtMs must not be treated as fresh")
        assertTrue(!ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: 0, nowMs: nowMs), "zero addedAtMs must not be treated as fresh")
        assertTrue(!ImageAttachmentRecoveryPolicy.isUploadedCacheEntryFresh(addedAtMs: farFuture, nowMs: nowMs), "far-future addedAtMs must be rejected")
    }

    static func testMissingInboxDetectionAndIDExtraction() {
        let rawAlexError = "[invalid_attachments] media attachment a3a8aa77a9cf88ae not found in inbox"
        assertTrue(ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(rawAlexError), "must detect Alex's exact error")
        assertEqual(
            ImageAttachmentRecoveryPolicy.extractMissingAttachmentIDs(from: rawAlexError),
            Set(["a3a8aa77a9cf88ae"]),
            "must extract 16-hex attachment id"
        )

        let ruExpired = "Вложение не найдено или устарело: 0123456789abcdef"
        assertTrue(ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(ruExpired), "must detect localized Russian expired attachment error")
        assertEqual(
            ImageAttachmentRecoveryPolicy.extractMissingAttachmentIDs(from: ruExpired),
            Set(["0123456789abcdef"]),
            "must extract id from Russian localized error"
        )

        let zhExpired = "附件不存在或已过期: fedcba9876543210"
        assertTrue(ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(zhExpired), "must detect Chinese expired attachment error")

        let corruptImage = "PNG image is truncated or incomplete (missing IEND marker)"
        assertTrue(!ImageAttachmentRecoveryPolicy.isMissingInboxAttachmentMessage(corruptImage), "must NOT treat corrupt PNG as missing inbox attachment")
        assertEqual(ImageAttachmentRecoveryPolicy.extractMissingAttachmentIDs(from: corruptImage), [], "must extract no IDs from non-missing errors")
    }

    static func testMagicByteMimeAndExtensionDetection() {
        let png = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D])
        let pngRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: png)
        assertEqual(pngRes.mimeType, "image/png", "PNG mime")
        assertEqual(pngRes.fileExtension, "png", "PNG ext")

        let jpg = Data([0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10])
        let jpgRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: jpg)
        assertEqual(jpgRes.mimeType, "image/jpeg", "JPEG mime")
        assertEqual(jpgRes.fileExtension, "jpg", "JPEG ext")

        let gif = Data("GIF89a......".utf8)
        let gifRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: gif)
        assertEqual(gifRes.mimeType, "image/gif", "GIF mime")
        assertEqual(gifRes.fileExtension, "gif", "GIF ext")

        let webp = Data("RIFF\u{00}\u{00}\u{00}\u{00}WEBP".utf8)
        let webpRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: webp)
        assertEqual(webpRes.mimeType, "image/webp", "WebP mime")
        assertEqual(webpRes.fileExtension, "webp", "WebP ext")

        let heic = Data([0x00, 0x00, 0x00, 0x18, 0x66, 0x74, 0x79, 0x70, 0x68, 0x65, 0x69, 0x63])
        let heicRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: heic)
        assertEqual(heicRes.mimeType, "image/heic", "HEIC mime")
        assertEqual(heicRes.fileExtension, "heic", "HEIC ext")

        let avif = Data([0x00, 0x00, 0x00, 0x18, 0x66, 0x74, 0x79, 0x70, 0x61, 0x76, 0x69, 0x66])
        let avifRes = ImageAttachmentRecoveryPolicy.detectImageMimeAndExtension(for: avif)
        assertEqual(avifRes.mimeType, "image/avif", "AVIF mime")
        assertEqual(avifRes.fileExtension, "avif", "AVIF ext")
    }
}
