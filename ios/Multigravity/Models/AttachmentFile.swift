import Foundation

public enum UploadState: String, Codable, Sendable {
    case compressing, pending, uploading, done, failed
}

/// Describes a video exceeding the active transport ceiling (64 MB on relay pool, 200 MB on direct),
/// awaiting user confirmation to hardware-compress into MP4 before uploading.
public struct PendingOversizedVideo: Identifiable, Equatable, Sendable {
    public let id: String
    public let assetLocalIdentifier: String?
    public let sourceURL: URL?
    public let ownsSourceFile: Bool
    public let existingFileId: String?
    public let name: String
    public let sizeBytes: Int64
    public let maxBytes: Int64
    public let isRelay: Bool

    public init(
        id: String = UUID().uuidString,
        assetLocalIdentifier: String? = nil,
        sourceURL: URL? = nil,
        ownsSourceFile: Bool = false,
        existingFileId: String? = nil,
        name: String,
        sizeBytes: Int64,
        maxBytes: Int64,
        isRelay: Bool
    ) {
        self.id = id
        self.assetLocalIdentifier = assetLocalIdentifier
        self.sourceURL = sourceURL
        self.ownsSourceFile = ownsSourceFile
        self.existingFileId = existingFileId
        self.name = name
        self.sizeBytes = sizeBytes
        self.maxBytes = maxBytes
        self.isRelay = isRelay
    }
}

/// A non-image file attached to the draft (document, archive, source file).
///
/// The file is copied into app storage (`fileName` inside the draft's directory) as soon as it is
/// picked and uploaded to the gateway in the background. Once `state == .done`, `attachmentId` and
/// `line` come from the gateway and are what the message actually references.
public struct DraftFile: Identifiable, Codable, Equatable, Sendable {
    public var id: String
    public var name: String
    public var size: Int64
    /// File name of the local copy inside the draft directory (relative: container paths change across updates).
    public var fileName: String
    public var state: UploadState
    public var progress: Double
    public var attachmentId: String?
    public var line: String?
    public var error: String?
    public var estimatedTokens: Int64?
    public var mimeType: String?
    public var sha256: String?
    public var gatewayPath: String?
    public var kind: String?
    
    public init(
        id: String = UUID().uuidString,
        name: String,
        size: Int64,
        fileName: String,
        state: UploadState = .pending,
        progress: Double = 0,
        attachmentId: String? = nil,
        line: String? = nil,
        error: String? = nil,
        estimatedTokens: Int64? = nil,
        mimeType: String? = nil,
        sha256: String? = nil,
        gatewayPath: String? = nil,
        kind: String? = nil
    ) {
        self.id = id
        self.name = name
        self.size = size
        self.fileName = fileName
        self.state = state
        self.progress = progress
        self.attachmentId = attachmentId
        self.line = line
        self.error = error
        self.estimatedTokens = estimatedTokens
        self.mimeType = mimeType
        self.sha256 = sha256
        self.gatewayPath = gatewayPath
        self.kind = kind
    }
    
    public var isUploaded: Bool { state == .done && attachmentId != nil }

    public var isVideo: Bool {
        if let kind = kind?.lowercased(), kind == "video" { return true }
        if let mime = mimeType?.lowercased(), mime.hasPrefix("video/") { return true }
        return AttachmentRules.isVideoName(name)
    }

    /// Effective token estimate: server-provided value when available, otherwise lightweight local heuristic.
    public var resolvedEstimatedTokens: Int64 {
        if let est = estimatedTokens, est > 0 { return est }
        return AttachmentRules.estimateLocalTokens(name: name, size: size)
    }
}

/// Response of POST /api/v1/attachments.
public struct UploadedAttachment: Codable, Sendable {
    public let id: String
    public let path: String
    public let name: String
    public let size: Int64
    public let mime: String
    public let sha256: String
    public let kind: String
    public let line: String
    public let estimatedTokens: Int64?
}

/// Reference sent in SendUserCascadeMessage; the gateway resolves it to a path block in the text.
public nonisolated struct AttachmentRef: Codable, Sendable {
    public let id: String
}

/// Client-side mirror of the gateway's attachment rules (internal/proxy/attachments.go), so that
/// obviously unsupported files are rejected before any bytes are uploaded. The gateway remains the
/// source of truth.
public enum AttachmentRules {
    public static let maxFileBytes: Int64 = 50 * 1024 * 1024
    public static let maxMediaFileBytes: Int64 = 200 * 1024 * 1024
    public static let maxRelayMediaFileBytes: Int64 = 64 * 1024 * 1024
    public static let maxFilesPerMessage = 24
    public static let maxTotalBytes: Int64 = 100 * 1024 * 1024
    public static let maxMediaTotalBytes: Int64 = 400 * 1024 * 1024
    /// Canonical Simplified Chinese attachment block header (preserved for legacy compatibility).
    public static let blockHeader = "📎 附件（已上传到本机，可直接读取）："

    /// Localized attachment block header matching the active app locale.
    public static var localizedBlockHeader: String {
        String(localized: "📎 附件（已上传到本机，可直接读取）：")
    }

    private static let knownBlockHeaders: [String] = [
        blockHeader,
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
        "📎 Lampiran (dimuat naik secara tempatan, sedia dibaca):",
    ]

    private static let structuralHeaderRegex = try! NSRegularExpression(
        pattern: #"^(📎 [^\r\n]{2,120}[:：])\r?\n-\s+.+?\s+\([^,()]*,\s*[^()]+\)\s*$"#,
        options: [.anchorsMatchLines]
    )

    public static func hasAttachmentBlock(in text: String) -> Bool {
        lastHeaderRange(in: text) != nil
    }

    private static func lastHeaderRange(in text: String) -> Range<String.Index>? {
        var best: Range<String.Index>? = nil
        let localized = localizedBlockHeader
        for header in [localized] + knownBlockHeaders {
            if let r = text.range(of: header, options: .backwards) {
                if best == nil || r.lowerBound > best!.lowerBound {
                    best = r
                }
            }
        }
        let ns = text as NSString
        let matches = structuralHeaderRegex.matches(in: text, range: NSRange(location: 0, length: ns.length))
        if let last = matches.last, last.numberOfRanges >= 2,
           let r = Range(last.range(at: 1), in: text) {
            if best == nil || r.lowerBound > best!.lowerBound {
                best = r
            }
        }
        return best
    }

    private static let videoExtensions: Set<String> = [
        "mp4", "mov", "m4v", "webm", "mkv", "avi", "flv", "wmv", "3gp"
    ]

    private static let largeMediaExtensions: Set<String> = Set([
        "mp3", "m4a", "wav", "aac", "flac", "ogg", "oga", "opus", "aif", "aiff", "wma", "amr", "caf"
    ]).union(videoExtensions)

    public static func isVideoName(_ name: String) -> Bool {
        let ext = (name as NSString).pathExtension.lowercased()
        return videoExtensions.contains(ext)
    }

    public static func isLargeMediaName(_ name: String) -> Bool {
        let ext = (name as NSString).pathExtension.lowercased()
        return largeMediaExtensions.contains(ext)
    }

    public static var configuredMaxUploadMB: Int {
        ShareExtensionHandoff.configuredMaxUploadMB()
    }

    public static var configuredMaxUploadBytes: Int64 {
        Int64(configuredMaxUploadMB) * 1024 * 1024
    }

    public static func maxFileBytes(for name: String, isRelay: Bool, forceVideo: Bool = false) -> Int64 {
        let directCap = configuredMaxUploadBytes
        return isRelay ? min(directCap, maxRelayMediaFileBytes) : directCap
    }

    public enum ValidationOutcome: Sendable {
        case allowed
        case oversizedVideo(maxBytes: Int64, isRelay: Bool)
        case rejected(String)
    }

    public static func estimateLocalTokens(name: String, size: Int64) -> Int64 {
        guard size > 0 else { return 0 }
        let ext = (name as NSString).pathExtension.lowercased()
        switch ext {
        case "pdf":
            return max(250, min(size / 24, 500_000))
        case "docx", "doc", "pptx", "ppt", "xlsx", "xls", "xlsm", "odt", "rtf", "epub":
            return max(150, min(size / 10, 500_000))
        case "png", "jpg", "jpeg", "gif", "webp", "heic", "heif", "bmp", "avif":
            return max(258, min(size / 1500, 2048))
        case "mp3", "m4a", "wav", "aac", "ogg", "amr", "flac":
            return max(64, min(size / 512, 200_000))
        case "mp4", "mov", "webm", "mkv":
            return max(256, min(size / 1200, 300_000))
        case "zip", "tar", "gz", "tgz", "7z", "exe", "dmg", "apk", "bin":
            return 0
        default:
            return max(1, size / 4)
        }
    }
    
    private static let allowedExtensions: Set<String> = [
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
    ]
    
    public static func isAllowedName(_ name: String) -> Bool {
        return true
    }
    
    /// Structured validation distinguishing oversized videos (which can be compressed) from hard rejections.
    public static func checkFile(
        name: String,
        size: Int64,
        existing: [DraftFile],
        isRelay: Bool = false,
        forceVideo: Bool = false
    ) -> ValidationOutcome {
        if name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            return .rejected(String(localized: "文件名无效"))
        }
        if size <= 0 {
            return .rejected(String(localized: "文件为空：\(name)"))
        }
        if existing.count >= maxFilesPerMessage {
            return .rejected(String(localized: "一条消息最多附带 \(maxFilesPerMessage) 个文件", locale: AppUILanguage.westernDigitLocale))
        }
        let isVideo = forceVideo || isVideoName(name)
        let isLarge = isVideo || isLargeMediaName(name)
        let directCap = configuredMaxUploadBytes
        let fileCap = maxFileBytes(for: name, isRelay: isRelay, forceVideo: forceVideo)
        let relayCapped = isRelay && directCap > fileCap
        if size > fileCap {
            if isVideo {
                return .oversizedVideo(maxBytes: fileCap, isRelay: isRelay)
            }
            let capMB = fileCap / 1024 / 1024
            if relayCapped {
                let directMB = configuredMaxUploadMB
                return .rejected(String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高 \(directMB)MB）：\(name)", locale: AppUILanguage.westernDigitLocale))
            }
            return .rejected(String(localized: "文件超过 \(capMB)MB：\(name)", locale: AppUILanguage.westernDigitLocale))
        }
        let hasMedia = isLarge || existing.contains { isLargeMediaName($0.name) }
        let totalCap = max(hasMedia ? maxMediaTotalBytes : maxTotalBytes, directCap * 2)
        let existingBytes = existing.reduce(Int64(0)) { $0 + $1.size }
        if existingBytes + size > totalCap {
            if isVideo {
                let remainingTotal = min(totalCap - existingBytes, fileCap)
                if remainingTotal >= 4 * 1024 * 1024 {
                    return .oversizedVideo(maxBytes: remainingTotal, isRelay: isRelay)
                }
            }
            return .rejected(String(localized: "附件总大小超过 \(totalCap / 1024 / 1024)MB", locale: AppUILanguage.westernDigitLocale))
        }
        return .allowed
    }

    /// Returns a user-facing rejection reason, or nil when the file may be attached.
    public static func validate(name: String, size: Int64, existing: [DraftFile], isRelay: Bool = false) -> String? {
        switch checkFile(name: name, size: size, existing: existing, isRelay: isRelay) {
        case .allowed:
            return nil
        case .rejected(let reason):
            return reason
        case .oversizedVideo(let maxBytes, let relay):
            let capMB = maxBytes / 1024 / 1024
            let directMB = configuredMaxUploadMB
            if relay && directMB > Int(capMB) {
                return String(localized: "当前通过中继连接，单文件上限 \(capMB)MB（局域网直连最高 \(directMB)MB）：\(name)", locale: AppUILanguage.westernDigitLocale)
            }
            return String(localized: "文件超过 \(capMB)MB：\(name)", locale: AppUILanguage.westernDigitLocale)
        }
    }
    
    /// Same text the gateway appends to the user's message, used for optimistic bubbles.
    public static func formatBlock(_ files: [DraftFile]) -> String {
        let lines = files.compactMap { $0.line }.filter { !$0.isEmpty }
        guard !lines.isEmpty else { return "" }
        return localizedBlockHeader + "\n" + lines.joined(separator: "\n")
    }
    
    public static func appendBlock(to text: String, files: [DraftFile]) -> String {
        let block = formatBlock(files)
        guard !block.isEmpty else { return text }
        if text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { return block }
        var base = text
        while base.hasSuffix("\n") { base.removeLast() }
        return base + "\n\n" + block
    }
    
    public struct ParsedFile: Identifiable, Hashable, Sendable {
        public var id: String { path }
        public let path: String
        public let name: String
        public let ext: String
        public let sizeLabel: String
    }
    
    private static let lineRegex = try! NSRegularExpression(pattern: #"^- (.+) \(([^,()]*), ([^()]+)\)$"#)
    
    /// Splits a user message into its body text and the attachment lines the gateway appended.
    public static func parseBlock(_ text: String) -> (body: String, files: [ParsedFile]) {
        guard let headerRange = lastHeaderRange(in: text) else { return (text, []) }
        let tail = text[headerRange.upperBound...].trimmingCharacters(in: .newlines)
        var files: [ParsedFile] = []
        for raw in tail.components(separatedBy: "\n") {
            let line = raw.trimmingCharacters(in: .whitespaces)
            let ns = line as NSString
            guard let m = lineRegex.firstMatch(in: line, range: NSRange(location: 0, length: ns.length)), m.numberOfRanges == 4 else { continue }
            let path = ns.substring(with: m.range(at: 1))
            var name = path.split(whereSeparator: { $0 == "/" || $0 == "\\" }).last.map(String.init) ?? path
            // strip the "<id16>-" prefix the gateway adds to avoid collisions
            if name.count > 17 {
                let idx = name.index(name.startIndex, offsetBy: 16)
                let prefix = name[name.startIndex..<idx]
                if name[idx] == "-" && prefix.allSatisfy({ $0.isHexDigit && !$0.isUppercase }) {
                    name = String(name[name.index(after: idx)...])
                }
            }
            let rawSize = ns.substring(with: m.range(at: 3))
            let localizedSize = (rawSize == "已上传") ? String(localized: "已上传") : rawSize
            files.append(ParsedFile(path: path, name: name, ext: ns.substring(with: m.range(at: 2)), sizeLabel: localizedSize))
        }
        guard !files.isEmpty else { return (text, []) }
        let body = String(text[text.startIndex..<headerRange.lowerBound]).trimmingCharacters(in: .whitespacesAndNewlines)
        return (body, files)
    }
}
