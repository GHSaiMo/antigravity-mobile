import SwiftUI
import Photos

public struct IdentifiableImage: Identifiable, Hashable {
    public let id: String
    public let image: UIImage?
    public let url: URL?
    public let imageData: Data?

    /// Fast, deterministic O(1) content fingerprint for inline `Data` images (length + sampled head/mid/tail bytes).
    public nonisolated static func fingerprint(for data: Data) -> String {
        var hash: UInt64 = 14695981039346656037
        let count = data.count
        var len = UInt64(count)
        for _ in 0..<8 {
            hash ^= (len & 0xff)
            hash = hash &* 1099511628211
            len >>= 8
        }
        data.withUnsafeBytes { raw in
            guard let ptr = raw.bindMemory(to: UInt8.self).baseAddress, count > 0 else { return }
            let sampleSpan = 1024
            if count <= sampleSpan * 3 {
                for i in 0..<count {
                    hash ^= UInt64(ptr[i])
                    hash = hash &* 1099511628211
                }
            } else {
                let midStart = (count - sampleSpan) / 2
                let tailStart = count - sampleSpan
                for start in [0, midStart, tailStart] {
                    for i in start..<(start + sampleSpan) {
                        hash ^= UInt64(ptr[i])
                        hash = hash &* 1099511628211
                    }
                }
            }
        }
        return String(format: "%x_%016llx", count, hash)
    }

    private static func deriveID(image: UIImage?, url: URL?, imageData: Data?) -> String {
        if let url {
            return "url:\(url.absoluteString)"
        }
        if let imageData {
            return "data:\(Self.fingerprint(for: imageData))"
        }
        if let image {
            return "img:\(ObjectIdentifier(image).hashValue)"
        }
        return "empty:\(UUID().uuidString)"
    }
    
    public init(id: String? = nil, image: UIImage) {
        self.id = id ?? Self.deriveID(image: image, url: nil, imageData: nil)
        self.image = image
        self.url = nil
        self.imageData = nil
    }
    
    public init(id: String? = nil, url: URL) {
        self.id = id ?? Self.deriveID(image: nil, url: url, imageData: nil)
        self.image = nil
        self.url = url
        self.imageData = nil
    }
    
    public init(id: String? = nil, image: UIImage?, url: URL?, imageData: Data? = nil) {
        self.id = id ?? Self.deriveID(image: image, url: url, imageData: imageData)
        self.image = image
        self.url = url
        self.imageData = imageData
    }

    public init(id: String? = nil, imageData: Data, url: URL? = nil) {
        self.id = id ?? Self.deriveID(image: nil, url: url, imageData: imageData)
        self.image = nil
        self.url = url
        self.imageData = imageData
    }
    
    public func hash(into hasher: inout Hasher) {
        hasher.combine(id)
    }
    
    public static func == (lhs: IdentifiableImage, rhs: IdentifiableImage) -> Bool {
        lhs.id == rhs.id
    }
}

public struct ImageGalleryData: Identifiable, Hashable {
    public let id: UUID
    public let items: [IdentifiableImage]
    public let initialIndex: Int
    
    public init(id: UUID = UUID(), items: [IdentifiableImage], initialIndex: Int = 0) {
        self.id = id
        self.items = items
        self.initialIndex = max(0, min(initialIndex, max(0, items.count - 1)))
    }
    
    public init(image: UIImage) {
        self.init(items: [IdentifiableImage(image: image)], initialIndex: 0)
    }
    
    public init(url: URL) {
        self.init(items: [IdentifiableImage(url: url)], initialIndex: 0)
    }
    
    public init(item: IdentifiableImage) {
        self.init(items: [item], initialIndex: 0)
    }
    
    public func hash(into hasher: inout Hasher) {
        hasher.combine(id)
    }
    
    public static func == (lhs: ImageGalleryData, rhs: ImageGalleryData) -> Bool {
        lhs.id == rhs.id
    }
}
