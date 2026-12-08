import Foundation
import UIKit

/// Represents a user follow-up message queued during an active Agent execution.
public nonisolated struct QueuedMessageItem: Identifiable, Sendable, Codable, Hashable {
    public let id: String
    public let text: String
    public let createdAt: String?
    public let media: [String]?
    public let imageUrls: [String]?
    /// 发送时附带的客户端消息 id（网关写进 tags，读队列时还原）；不是经网关发的消息为 nil。
    public let clientMessageId: String?
    
    public init(
        id: String = "queue-\(UUID().uuidString)",
        text: String,
        createdAt: String? = nil,
        media: [String]? = nil,
        imageUrls: [String]? = nil,
        clientMessageId: String? = nil
    ) {
        self.id = id
        self.text = text
        self.createdAt = createdAt ?? ISO8601DateFormatter().string(from: Date())
        self.media = media
        self.imageUrls = imageUrls
        self.clientMessageId = clientMessageId
    }
    
    /// Filtered image-only URLs (never treating .mp4/.mov/.pdf/non-image URIs as photos).
    public var filteredImageUrls: [String] {
        guard let urls = imageUrls, !urls.isEmpty else { return [] }
        return urls.filter { FileIconResolver.isImage(for: $0) }
    }

    public var hasAttachments: Bool {
        (media != nil && !media!.isEmpty) || !filteredImageUrls.isEmpty
    }
    
    public func decodedImages() -> [UIImage] {
        guard let media = media, !media.isEmpty else { return [] }
        return media.compactMap { raw in
            let cleaned: String
            if let commaIndex = raw.firstIndex(of: ",") {
                cleaned = String(raw[raw.index(after: commaIndex)...])
            } else {
                cleaned = raw
            }
            guard let data = Data(base64Encoded: cleaned) else { return nil }
            return UIImage(data: data)
        }
    }
}
