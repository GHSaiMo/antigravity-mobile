import AVFoundation
import Foundation
import Photos

/// Handles PHAsset video probing/export (including iCloud downloads & slow-mo compositions)
/// and hardware-accelerated H.264/AAC MP4 compression targeting the active transport ceiling
/// (64 MB over relay pool, 200 MB over direct connection).
public enum VideoAttachmentProcessor {
    private static let audioBudgetBps: Double = 128_000
    private static let minVideoBps: Int = 350_000
    private static let maxVideoBps: Int = 8_000_000

    public enum ProcessorError: LocalizedError {
        case assetNotFound
        case unreadableVideo
        case exportFailed(String)
        case stillExceedsLimit(capMB: Int64, actualMB: Double)

        public var errorDescription: String? {
            switch self {
            case .assetNotFound:
                return String(localized: "无法在相册中找到该视频")
            case .unreadableVideo:
                return String(localized: "无法读取视频内容")
            case .exportFailed(let detail):
                return detail.isEmpty ? String(localized: "视频压缩失败") : detail
            case .stillExceedsLimit(let capMB, let actualMB):
                let formatted = String(format: "%.1f", actualMB)
                return String(localized: "压缩后仍超过 \(capMB)MB 上限（约 \(formatted)MB），请裁剪视频时长后再试", locale: AppUILanguage.westernDigitLocale)
            }
        }
    }

    public struct VideoAssetMetadata: Sendable {
        public let name: String
        public let estimatedSize: Int64
    }

    /// Zero-copy metadata inspection of a Photos library video asset.
    public static func probeAsset(_ asset: PHAsset) -> VideoAssetMetadata {
        let resources = PHAssetResource.assetResources(for: asset)
        let preferred = resources.first(where: { $0.type == .fullSizeVideo })
            ?? resources.first(where: { $0.type == .video })
            ?? resources.first

        var name = preferred?.originalFilename.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if name.isEmpty {
            name = "video_\(Int(Date().timeIntervalSince1970)).mp4"
        } else if (name as NSString).pathExtension.isEmpty {
            name += ".mp4"
        }

        let estimated = (preferred?.value(forKey: "fileSize") as? NSNumber)?.int64Value ?? -1
        return VideoAssetMetadata(name: name, estimatedSize: estimated)
    }

    /// Replaces the file extension with `.mp4` for compressed video output display names.
    public static func compressedDisplayName(_ originalName: String) -> String {
        let base = (originalName as NSString).deletingPathExtension
        let clean = base.trimmingCharacters(in: .whitespacesAndNewlines)
        return "\(clean.isEmpty ? "video" : clean).mp4"
    }

    /// Fetches the playable `AVAsset` for a `PHAsset` (allowing iCloud downloads with progress).
    public static func loadAVAsset(
        for phAsset: PHAsset,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> AVAsset {
        nonisolated final class RequestBox: @unchecked Sendable {
            let lock = NSLock()
            var finished = false
            var requestID: PHImageRequestID = PHInvalidImageRequestID
            var cancelledBeforeStart = false
        }
        let box = RequestBox()
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { cont in
                let options = PHVideoRequestOptions()
                options.version = .current
                options.deliveryMode = .highQualityFormat
                options.isNetworkAccessAllowed = true
                options.progressHandler = { progress, _, _, _ in
                    if progress > 0 && progress < 1 {
                        onProgress?(progress * 0.25)
                    }
                }
                let alreadyCancelled: Bool = {
                    box.lock.lock()
                    defer { box.lock.unlock() }
                    if box.cancelledBeforeStart || Task.isCancelled {
                        box.finished = true
                        return true
                    }
                    return false
                }()
                if alreadyCancelled {
                    cont.resume(throwing: CancellationError())
                    return
                }
                let reqID = PHImageManager.default().requestAVAsset(forVideo: phAsset, options: options) { avAsset, _, info in
                    let shouldResume: Bool = {
                        box.lock.lock()
                        defer { box.lock.unlock() }
                        guard !box.finished else { return false }
                        box.finished = true
                        return true
                    }()
                    guard shouldResume else { return }
                    if let cancelled = info?[PHImageCancelledKey] as? Bool, cancelled {
                        cont.resume(throwing: CancellationError())
                        return
                    }
                    if let avAsset {
                        cont.resume(returning: avAsset)
                    } else {
                        let err = (info?[PHImageErrorKey] as? NSError)?.localizedDescription ?? ""
                        cont.resume(throwing: ProcessorError.exportFailed(err.isEmpty ? String(localized: "无法从相册加载视频") : err))
                    }
                }
                let needImmediateCancel: Bool = {
                    box.lock.lock()
                    defer { box.lock.unlock() }
                    box.requestID = reqID
                    return box.cancelledBeforeStart && !box.finished
                }()
                if needImmediateCancel {
                    PHImageManager.default().cancelImageRequest(reqID)
                }
            }
        } onCancel: {
            let idToCancel: PHImageRequestID = {
                box.lock.lock()
                defer { box.lock.unlock() }
                box.cancelledBeforeStart = true
                return box.requestID
            }()
            if idToCancel != PHInvalidImageRequestID {
                PHImageManager.default().cancelImageRequest(idToCancel)
            }
        }
    }

    /// Exports an original video `PHAsset` to `destinationDirectory` without re-encoding when possible.
    public static func exportOriginalVideo(
        asset phAsset: PHAsset,
        preferredName: String,
        to destinationDirectory: URL,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> (url: URL, name: String, size: Int64) {
        let avAsset = try await loadAVAsset(for: phAsset, onProgress: onProgress)
        try Task.checkCancellation()
        try FileManager.default.createDirectory(at: destinationDirectory, withIntermediateDirectories: true)

        if let urlAsset = avAsset as? AVURLAsset {
            let ext = urlAsset.url.pathExtension.isEmpty
                ? ((preferredName as NSString).pathExtension.isEmpty ? "mov" : (preferredName as NSString).pathExtension)
                : urlAsset.url.pathExtension
            var resolvedName = preferredName
            if (resolvedName as NSString).pathExtension.isEmpty {
                resolvedName += ".\(ext)"
            }
            let safeName = safeLocalFileName(resolvedName)
            let target = destinationDirectory.appendingPathComponent("\(UUID().uuidString)-\(safeName)")
            if FileManager.default.fileExists(atPath: target.path) {
                try? FileManager.default.removeItem(at: target)
            }
            try FileManager.default.copyItem(at: urlAsset.url, to: target)
            let size = ((try? FileManager.default.attributesOfItem(atPath: target.path))?[.size] as? NSNumber)?.int64Value ?? 0
            return (target, resolvedName, size)
        }

        // Slow-mo / edited AVComposition: export via AVAssetExportSession passthrough/highest quality.
        let resolvedName = compressedDisplayName(preferredName)
        let target = destinationDirectory.appendingPathComponent("\(UUID().uuidString)-\(safeLocalFileName(resolvedName))")
        let preset = AVAssetExportPresetHighestQuality
        guard let session = AVAssetExportSession(asset: avAsset, presetName: preset) else {
            throw ProcessorError.unreadableVideo
        }
        let fileType: AVFileType = session.supportedFileTypes.contains(.mp4) ? .mp4 : .mov
        do {
            try await runExportSession(session, outputURL: target, fileType: fileType, onProgress: onProgress)
        } catch {
            try? FileManager.default.removeItem(at: target)
            throw error
        }
        let size = ((try? FileManager.default.attributesOfItem(atPath: target.path))?[.size] as? NSNumber)?.int64Value ?? 0
        return (target, resolvedName, size)
    }

    /// Compresses a local video file URL into an H.264/AAC MP4 at `outputURL` sized within `maxAllowedBytes`.
    public static func compressFileToFit(
        sourceURL: URL,
        outputURL: URL,
        maxAllowedBytes: Int64,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> Int64 {
        let asset = AVURLAsset(url: sourceURL)
        return try await compressAVAssetToFit(
            asset: asset,
            outputURL: outputURL,
            maxAllowedBytes: maxAllowedBytes,
            onProgress: onProgress
        )
    }

    /// Loads a Photos `PHAsset` and compresses it directly into `outputURL` sized within `maxAllowedBytes`.
    public static func compressPHAssetToFit(
        localIdentifier: String,
        outputURL: URL,
        maxAllowedBytes: Int64,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> Int64 {
        let fetchResult = PHAsset.fetchAssets(withLocalIdentifiers: [localIdentifier], options: nil)
        guard let phAsset = fetchResult.firstObject else {
            throw ProcessorError.assetNotFound
        }
        let avAsset = try await loadAVAsset(for: phAsset) { dl in
            onProgress?(min(0.20, dl))
        }
        try Task.checkCancellation()
        return try await compressAVAssetToFit(
            asset: avAsset,
            outputURL: outputURL,
            maxAllowedBytes: maxAllowedBytes
        ) { enc in
            onProgress?(0.20 + enc * 0.79)
        }
    }

    /// Core bitrate-budgeted hardware H.264/AAC compressor with automatic 2nd pass and preset fallback.
    private static func compressAVAssetToFit(
        asset: AVAsset,
        outputURL: URL,
        maxAllowedBytes: Int64,
        onProgress: (@Sendable (Double) -> Void)?
    ) async throws -> Int64 {
        let duration = try await asset.load(.duration)
        let durationSec = max(1.0, CMTimeGetSeconds(duration).isFinite ? CMTimeGetSeconds(duration) : 30.0)
        let videoTracks = try await asset.loadTracks(withMediaType: .video)
        guard let videoTrack = videoTracks.first else {
            throw ProcessorError.unreadableVideo
        }
        let naturalSize = try await videoTrack.load(.naturalSize)
        let preferredTransform = try await videoTrack.load(.preferredTransform)

        let firstBudgetBytes = max(Int64(1_048_576), Int64(Double(maxAllowedBytes) * 0.88))
        let firstBitrate = computeVideoBitrate(targetBytes: firstBudgetBytes, durationSec: durationSec)
        let firstSize = targetDimensions(naturalSize: naturalSize, targetVideoBps: firstBitrate)

        do {
            try await transcodeWithReaderWriter(
                asset: asset,
                videoTrack: videoTrack,
                preferredTransform: preferredTransform,
                durationSec: durationSec,
                outputURL: outputURL,
                targetSize: firstSize,
                targetVideoBps: firstBitrate,
                onProgress: onProgress
            )
        } catch is CancellationError {
            try? FileManager.default.removeItem(at: outputURL)
            throw CancellationError()
        } catch {
            // Fallback for exotic container/codec combinations: AVAssetExportSession preset transcode.
            try? FileManager.default.removeItem(at: outputURL)
            let fallbackPreset = firstBitrate < 1_500_000 ? AVAssetExportPresetMediumQuality : AVAssetExportPreset1280x720
            guard let session = AVAssetExportSession(asset: asset, presetName: fallbackPreset) else {
                throw ProcessorError.exportFailed(error.localizedDescription)
            }
            let fileType: AVFileType = session.supportedFileTypes.contains(.mp4) ? .mp4 : .mov
            try await runExportSession(session, outputURL: outputURL, fileType: fileType, onProgress: onProgress)
        }

        let firstSizeBytes = fileSize(at: outputURL)
        if firstSizeBytes > 0 && firstSizeBytes <= maxAllowedBytes {
            return firstSizeBytes
        }

        // VBR overshoot: run one tighter pass capped at 480p.
        try? FileManager.default.removeItem(at: outputURL)
        if firstSizeBytes > maxAllowedBytes {
            let ratio = max(0.25, min(0.80, Double(maxAllowedBytes) * 0.82 / Double(firstSizeBytes)))
            let secondBitrate = max(minVideoBps, min(maxVideoBps, Int(Double(firstBitrate) * ratio)))
            let secondSize = targetDimensions(naturalSize: naturalSize, maxShortSide: 480)
            do {
                try await transcodeWithReaderWriter(
                    asset: asset,
                    videoTrack: videoTrack,
                    preferredTransform: preferredTransform,
                    durationSec: durationSec,
                    outputURL: outputURL,
                    targetSize: secondSize,
                    targetVideoBps: secondBitrate,
                    onProgress: onProgress
                )
            } catch {
                try? FileManager.default.removeItem(at: outputURL)
                throw error
            }
            let secondSizeBytes = fileSize(at: outputURL)
            if secondSizeBytes > 0 && secondSizeBytes <= maxAllowedBytes {
                return secondSizeBytes
            }
            let actualMB = Double(secondSizeBytes) / 1_048_576.0
            try? FileManager.default.removeItem(at: outputURL)
            throw ProcessorError.stillExceedsLimit(capMB: maxAllowedBytes / 1_048_576, actualMB: actualMB)
        }

        try? FileManager.default.removeItem(at: outputURL)
        throw ProcessorError.exportFailed(String(localized: "视频压缩未生成有效文件"))
    }

    private static func computeVideoBitrate(targetBytes: Int64, durationSec: Double) -> Int {
        let totalBps = (Double(targetBytes) * 8.0) / max(1.0, durationSec)
        let videoBps = Int(totalBps - audioBudgetBps)
        return max(minVideoBps, min(maxVideoBps, videoBps))
    }

    private static func targetDimensions(naturalSize: CGSize, targetVideoBps: Int) -> CGSize {
        let maxShortSide: CGFloat
        if targetVideoBps < 900_000 {
            maxShortSide = 480
        } else if targetVideoBps < 2_200_000 {
            maxShortSide = 720
        } else {
            maxShortSide = 1080
        }
        return targetDimensions(naturalSize: naturalSize, maxShortSide: maxShortSide)
    }

    private static func targetDimensions(naturalSize: CGSize, maxShortSide: CGFloat) -> CGSize {
        let w = abs(naturalSize.width)
        let h = abs(naturalSize.height)
        guard w > 0, h > 0 else { return CGSize(width: 1280, height: 720) }
        let shortSide = min(w, h)
        let scale = shortSide > maxShortSide ? (maxShortSide / shortSide) : 1.0
        let evenW = max(16, Int((w * scale).rounded()) & ~1)
        let evenH = max(16, Int((h * scale).rounded()) & ~1)
        return CGSize(width: evenW, height: evenH)
    }

    private static func fileSize(at url: URL) -> Int64 {
        ((try? FileManager.default.attributesOfItem(atPath: url.path))?[.size] as? NSNumber)?.int64Value ?? 0
    }

    private static func safeLocalFileName(_ name: String) -> String {
        let bad = CharacterSet(charactersIn: "\\/:*?\"<>|").union(.controlCharacters)
        let cleaned = name.components(separatedBy: bad).joined(separator: "_")
        return String(cleaned.prefix(100))
    }

    private static func transcodeWithReaderWriter(
        asset: AVAsset,
        videoTrack: AVAssetTrack,
        preferredTransform: CGAffineTransform,
        durationSec: Double,
        outputURL: URL,
        targetSize: CGSize,
        targetVideoBps: Int,
        onProgress: (@Sendable (Double) -> Void)?
    ) async throws {
        try FileManager.default.createDirectory(at: outputURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        if FileManager.default.fileExists(atPath: outputURL.path) {
            try? FileManager.default.removeItem(at: outputURL)
        }

        let audioTracks = try await asset.loadTracks(withMediaType: .audio)
        let reader = try AVAssetReader(asset: asset)
        let writer = try AVAssetWriter(outputURL: outputURL, fileType: .mp4)
        writer.shouldOptimizeForNetworkUse = true

        // Video reader output -> hardware H.264 writer input
        let videoReaderSettings: [String: Any] = [
            kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
        ]
        let videoOutput = AVAssetReaderTrackOutput(track: videoTrack, outputSettings: videoReaderSettings)
        videoOutput.alwaysCopiesSampleData = false
        guard reader.canAdd(videoOutput) else { throw ProcessorError.unreadableVideo }
        reader.add(videoOutput)

        let videoWriterSettings: [String: Any] = [
            AVVideoCodecKey: AVVideoCodecType.h264,
            AVVideoWidthKey: Int(targetSize.width),
            AVVideoHeightKey: Int(targetSize.height),
            AVVideoScalingModeKey: AVVideoScalingModeResizeAspectFill,
            AVVideoCompressionPropertiesKey: [
                AVVideoAverageBitRateKey: targetVideoBps,
                AVVideoProfileLevelKey: AVVideoProfileLevelH264HighAutoLevel,
                AVVideoExpectedSourceFrameRateKey: 30,
                AVVideoMaxKeyFrameIntervalKey: 60
            ]
        ]
        let videoInput = AVAssetWriterInput(mediaType: .video, outputSettings: videoWriterSettings)
        videoInput.expectsMediaDataInRealTime = false
        videoInput.transform = preferredTransform
        guard writer.canAdd(videoInput) else { throw ProcessorError.exportFailed(String(localized: "无法初始化视频编码器")) }
        writer.add(videoInput)

        // Optional audio reader output -> AAC 128kbps writer input
        var audioOutput: AVAssetReaderTrackOutput?
        var audioInput: AVAssetWriterInput?
        if let audioTrack = audioTracks.first {
            let aOut = AVAssetReaderTrackOutput(
                track: audioTrack,
                outputSettings: [AVFormatIDKey: kAudioFormatLinearPCM]
            )
            aOut.alwaysCopiesSampleData = false
            let aIn = AVAssetWriterInput(
                mediaType: .audio,
                outputSettings: [
                    AVFormatIDKey: kAudioFormatMPEG4AAC,
                    AVNumberOfChannelsKey: 2,
                    AVSampleRateKey: 44_100,
                    AVEncoderBitRateKey: 128_000
                ]
            )
            aIn.expectsMediaDataInRealTime = false
            if reader.canAdd(aOut) && writer.canAdd(aIn) {
                reader.add(aOut)
                writer.add(aIn)
                audioOutput = aOut
                audioInput = aIn
            }
        }

        try Task.checkCancellation()
        guard writer.startWriting() else {
            throw ProcessorError.exportFailed(writer.error?.localizedDescription ?? String(localized: "无法写入压缩文件"))
        }
        guard reader.startReading() else {
            writer.cancelWriting()
            throw ProcessorError.exportFailed(reader.error?.localizedDescription ?? String(localized: "无法读取视频流"))
        }
        writer.startSession(atSourceTime: .zero)

        let cancelledFlag = CancelFlag()
        let videoDone = OnceFlag()
        let audioDone = OnceFlag()
        let vBox = UncheckedBox((videoInput, videoOutput))
        let aBox: UncheckedBox<(AVAssetWriterInput, AVAssetReaderTrackOutput)>? =
            (audioInput != nil && audioOutput != nil) ? UncheckedBox((audioInput!, audioOutput!)) : nil
        let rwBox = UncheckedBox((reader, writer))
        let group = DispatchGroup()
        let vQueue = DispatchQueue(label: "com.antigravity.mobile.video-compress.video", qos: .userInitiated)
        let aQueue = DispatchQueue(label: "com.antigravity.mobile.video-compress.audio", qos: .userInitiated)

        group.enter()
        if aBox != nil {
            group.enter()
        }

        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
                var lastPct = -1
                vBox.value.0.requestMediaDataWhenReady(on: vQueue) {
                    let (vIn, vOut) = vBox.value
                    func finishVideo() {
                        if videoDone.triggerIfNeeded() {
                            vIn.markAsFinished()
                            group.leave()
                        }
                    }
                    if cancelledFlag.isCancelled {
                        finishVideo()
                        return
                    }
                    while vIn.isReadyForMoreMediaData {
                        if cancelledFlag.isCancelled {
                            finishVideo()
                            return
                        }
                        if let sample = vOut.copyNextSampleBuffer() {
                            let pts = CMSampleBufferGetPresentationTimeStamp(sample)
                            if pts.isValid && pts.isNumeric && durationSec > 0 {
                                let ratio = min(0.99, max(0, CMTimeGetSeconds(pts) / durationSec))
                                let pct = Int((ratio * 100).rounded(.down))
                                if pct > lastPct {
                                    lastPct = pct
                                    onProgress?(ratio)
                                }
                            }
                            if !vIn.append(sample) {
                                finishVideo()
                                return
                            }
                        } else {
                            finishVideo()
                            return
                        }
                    }
                }

                if let aBox {
                    aBox.value.0.requestMediaDataWhenReady(on: aQueue) {
                        let (aIn, aOut) = aBox.value
                        func finishAudio() {
                            if audioDone.triggerIfNeeded() {
                                aIn.markAsFinished()
                                group.leave()
                            }
                        }
                        if cancelledFlag.isCancelled {
                            finishAudio()
                            return
                        }
                        while aIn.isReadyForMoreMediaData {
                            if cancelledFlag.isCancelled {
                                finishAudio()
                                return
                            }
                            if let sample = aOut.copyNextSampleBuffer() {
                                if !aIn.append(sample) {
                                    finishAudio()
                                    return
                                }
                            } else {
                                finishAudio()
                                return
                            }
                        }
                    }
                }

                group.notify(queue: DispatchQueue.global(qos: .userInitiated)) {
                    let (rd, wr) = rwBox.value
                    if cancelledFlag.isCancelled {
                        rd.cancelReading()
                        wr.cancelWriting()
                        cont.resume(throwing: CancellationError())
                        return
                    }
                    if rd.status == .failed {
                        wr.cancelWriting()
                        cont.resume(throwing: ProcessorError.exportFailed(rd.error?.localizedDescription ?? String(localized: "视频解码失败")))
                        return
                    }
                    wr.finishWriting {
                        if wr.status == .completed {
                            onProgress?(0.99)
                            cont.resume(returning: ())
                        } else {
                            cont.resume(throwing: ProcessorError.exportFailed(wr.error?.localizedDescription ?? String(localized: "视频编码失败")))
                        }
                    }
                }
            }
        } onCancel: {
            // Only signal cancelledFlag and drain writer inputs; never call reader.cancelReading()
            // concurrently while vQueue/aQueue may still be inside copyNextSampleBuffer().
            // group.notify cancels reader & writer safely once both queues finish.
            cancelledFlag.cancel()
            vQueue.async {
                if videoDone.triggerIfNeeded() {
                    vBox.value.0.markAsFinished()
                    group.leave()
                }
            }
            if let aBox {
                aQueue.async {
                    if audioDone.triggerIfNeeded() {
                        aBox.value.0.markAsFinished()
                        group.leave()
                    }
                }
            }
        }
    }

    private static func runExportSession(
        _ session: AVAssetExportSession,
        outputURL: URL,
        fileType: AVFileType,
        onProgress: (@Sendable (Double) -> Void)?
    ) async throws {
        try FileManager.default.createDirectory(at: outputURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        if FileManager.default.fileExists(atPath: outputURL.path) {
            try? FileManager.default.removeItem(at: outputURL)
        }
        session.outputURL = outputURL
        session.outputFileType = fileType
        session.shouldOptimizeForNetworkUse = true

        let box = UncheckedBox(session)
        let progressTask = Task.detached(priority: .utility) {
            var lastPct = -1
            while !Task.isCancelled {
                let p = Double(box.value.progress)
                let pct = Int((min(0.99, max(0, p)) * 100).rounded(.down))
                if pct > lastPct {
                    lastPct = pct
                    onProgress?(min(0.99, max(0, p)))
                }
                try? await Task.sleep(nanoseconds: 150_000_000)
            }
        }
        defer { progressTask.cancel() }

        try Task.checkCancellation()
        try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (cont: CheckedContinuation<Void, Error>) in
                if Task.isCancelled {
                    cont.resume(throwing: CancellationError())
                    return
                }
                box.value.exportAsynchronously {
                    let s = box.value
                    switch s.status {
                    case .completed:
                        onProgress?(0.99)
                        cont.resume(returning: ())
                    case .cancelled:
                        cont.resume(throwing: CancellationError())
                    default:
                        cont.resume(throwing: ProcessorError.exportFailed(s.error?.localizedDescription ?? String(localized: "视频导出失败")))
                    }
                }
            }
        } onCancel: {
            box.value.cancelExport()
        }
    }
}

nonisolated private final class CancelFlag: @unchecked Sendable {
    private let lock = NSLock()
    private var cancelled = false

    var isCancelled: Bool {
        lock.lock()
        defer { lock.unlock() }
        return cancelled
    }

    func cancel() {
        lock.lock()
        cancelled = true
        lock.unlock()
    }
}

nonisolated private final class OnceFlag: @unchecked Sendable {
    private let lock = NSLock()
    private var fired = false

    func triggerIfNeeded() -> Bool {
        lock.lock()
        defer { lock.unlock() }
        guard !fired else { return false }
        fired = true
        return true
    }
}

nonisolated private struct UncheckedBox<T>: @unchecked Sendable {
    let value: T
    init(_ value: T) { self.value = value }
}
