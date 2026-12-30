import Foundation
import ImageIO
import os
import UIKit

/// Wire representation of one gateway-persisted scheduled prompt targeting an existing conversation.
public nonisolated struct ScheduledPromptItem: Identifiable, Sendable, Codable, Hashable {
    public let id: String
    public let cascadeId: String
    public let clientMessageId: String?
    public let text: String
    public let deliverAtMs: Int64
    public let createdAtMs: Int64
    public let updatedAtMs: Int64?
    public let triggerKind: String?
    public let status: String
    public let missedAtMs: Int64?
    public let errorCode: String?
    public let lastError: String?
    public let targetModel: String?
    public let targetModelName: String?
    public let media: [String]?
    public let imageUrls: [String]?
    public let attachmentCount: Int?

    public init(
        id: String,
        cascadeId: String,
        clientMessageId: String? = nil,
        text: String,
        deliverAtMs: Int64,
        createdAtMs: Int64,
        updatedAtMs: Int64? = nil,
        triggerKind: String? = nil,
        status: String = "scheduled",
        missedAtMs: Int64? = nil,
        errorCode: String? = nil,
        lastError: String? = nil,
        targetModel: String? = nil,
        targetModelName: String? = nil,
        media: [String]? = nil,
        imageUrls: [String]? = nil,
        attachmentCount: Int? = nil
    ) {
        self.id = id
        self.cascadeId = cascadeId
        self.clientMessageId = clientMessageId
        self.text = text
        self.deliverAtMs = deliverAtMs
        self.createdAtMs = createdAtMs
        self.updatedAtMs = updatedAtMs
        self.triggerKind = triggerKind
        self.status = status
        self.missedAtMs = missedAtMs
        self.errorCode = errorCode
        self.lastError = lastError
        self.targetModel = targetModel
        self.targetModelName = targetModelName
        self.media = media
        self.imageUrls = imageUrls
        self.attachmentCount = attachmentCount
    }

    public var isMissed: Bool { status == "missed" }
    public var isFailed: Bool { status == "failed" }
    public var isDispatching: Bool { status == "dispatching" }
    public var isError: Bool { isMissed || isFailed }

    public var deliverDate: Date {
        Date(timeIntervalSince1970: TimeInterval(deliverAtMs) / 1000.0)
    }

    public var filteredImageUrls: [String] {
        guard let urls = imageUrls, !urls.isEmpty else { return [] }
        return urls.filter { FileIconResolver.isImage(for: $0) || $0.contains("/api/v1/attachments/") }
    }

    public var hasImageThumbnails: Bool {
        (media != nil && !media!.isEmpty) || !filteredImageUrls.isEmpty
    }

    public var totalAttachmentCount: Int {
        if let explicit = attachmentCount, explicit > 0 { return explicit }
        return max(media?.count ?? 0, filteredImageUrls.count)
    }

    public nonisolated static func decodeBase64Image(_ raw: String, maxPixelSize: Int? = nil) -> UIImage? {
        let cleaned: String
        if let commaIndex = raw.firstIndex(of: ",") {
            cleaned = String(raw[raw.index(after: commaIndex)...])
        } else {
            cleaned = raw
        }
        guard let data = Data(base64Encoded: cleaned) else { return nil }
        if let maxPixelSize, maxPixelSize > 0,
           let source = CGImageSourceCreateWithData(data as CFData, [kCGImageSourceShouldCache: false] as CFDictionary) {
            let options: [CFString: Any] = [
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceShouldCacheImmediately: true,
                kCGImageSourceThumbnailMaxPixelSize: maxPixelSize
            ]
            if let cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) {
                return UIImage(cgImage: cgImage)
            }
        }
        return UIImage(data: data)
    }

    public func decodedImages() -> [UIImage] {
        guard let media = media, !media.isEmpty else { return [] }
        return media.compactMap { Self.decodeBase64Image($0) }
    }

    private nonisolated struct ScheduledDisplayFormatters: @unchecked Sendable {
        let clock: DateFormatter
        let monthDayClock: DateFormatter
        init() {
            let c = DateFormatter()
            c.locale = Locale(identifier: "en_US_POSIX")
            c.timeZone = .autoupdatingCurrent
            c.dateFormat = "HH:mm"
            self.clock = c

            let md = DateFormatter()
            md.locale = Locale(identifier: "en_US_POSIX")
            md.timeZone = .autoupdatingCurrent
            md.dateFormat = "MM/dd HH:mm"
            self.monthDayClock = md
        }
    }

    private nonisolated static let displayFormattersLock = OSAllocatedUnfairLock(initialState: ScheduledDisplayFormatters())

    internal nonisolated static func formatShortClock(_ date: Date) -> String {
        displayFormattersLock.withLock { $0.clock.string(from: date) }
    }

    internal nonisolated static func formatMonthDayClock(_ date: Date) -> String {
        displayFormattersLock.withLock { $0.monthDayClock.string(from: date) }
    }

    public var shortClockLabel: String {
        Self.formatShortClock(deliverDate)
    }

    public func displayTimeLabel(now: Date = Date()) -> String {
        let cal = Calendar.current
        let clock = shortClockLabel
        if cal.isDate(deliverDate, inSameDayAs: now) {
            return String(localized: "今天 \(clock)", locale: AppUILanguage.westernDigitLocale)
        }
        if let tomorrow = cal.date(byAdding: .day, value: 1, to: now),
           cal.isDate(deliverDate, inSameDayAs: tomorrow) {
            return String(localized: "明天 \(clock)", locale: AppUILanguage.westernDigitLocale)
        }
        return Self.formatMonthDayClock(deliverDate)
    }

    public func relativeCountdownLabel(now: Date = Date()) -> String? {
        let secs = Int(deliverDate.timeIntervalSince(now))
        guard secs > 0 else { return nil }
        let mins = max(1, (secs + 30) / 60)
        if mins < 60 {
            return String(localized: "\(mins) 分钟后", locale: AppUILanguage.westernDigitLocale)
        }
        let hours = mins / 60
        let remMins = mins % 60
        if hours < 24 {
            if remMins == 0 {
                return String(localized: "\(hours) 小时后", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "\(hours)h \(remMins)m 后", locale: AppUILanguage.westernDigitLocale)
        }
        let days = hours / 24
        return String(localized: "\(days) 天后", locale: AppUILanguage.westernDigitLocale)
    }

    public var triggerBadgeLabel: String? {
        switch triggerKind {
        case "quota_reset_5h":
            return String(localized: "5h 重置")
        default:
            return nil
        }
    }
}

public nonisolated struct ScheduledPromptsResponse: Codable, Sendable {
    public let items: [ScheduledPromptItem]
    public let graceWindowSec: Int?
    public let serverNowMs: Int64?
}

public nonisolated struct ScheduledPromptMutationResponse: Codable, Sendable {
    public let ok: Bool?
    public let cascadeId: String?
    public let item: ScheduledPromptItem?
    public let graceWindowSec: Int?
    public let serverNowMs: Int64?
    public let code: String?
    public let error: String?

    public init(
        ok: Bool? = nil,
        cascadeId: String? = nil,
        item: ScheduledPromptItem? = nil,
        graceWindowSec: Int? = nil,
        serverNowMs: Int64? = nil,
        code: String? = nil,
        error: String? = nil
    ) {
        self.ok = ok
        self.cascadeId = cascadeId
        self.item = item
        self.graceWindowSec = graceWindowSec
        self.serverNowMs = serverNowMs
        self.code = code
        self.error = error
    }
}

public struct SchedulePromptPresentation: Identifiable {
    public let id = UUID()
    public let editingItem: ScheduledPromptItem?
    public let initialText: String
    public let initialModelID: String
    public let initialModelDisplayName: String
    public let attachmentCount: Int

    public init(
        editingItem: ScheduledPromptItem? = nil,
        initialText: String,
        initialModelID: String,
        initialModelDisplayName: String,
        attachmentCount: Int
    ) {
        self.editingItem = editingItem
        self.initialText = initialText
        self.initialModelID = initialModelID
        self.initialModelDisplayName = initialModelDisplayName
        self.attachmentCount = attachmentCount
    }
}
