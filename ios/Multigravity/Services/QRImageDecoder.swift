import CoreImage
import Foundation
import ImageIO
import Vision

/// Outcome of decoding QR codes from a static photo or screenshot selected from Photos.
nonisolated public enum QRImageDecodeOutcome: Equatable, Sendable {
    /// One or more QR code payloads were detected; pairing-like URIs are prioritized first.
    case detected([String])
    /// The image decoded cleanly, but no QR code was found inside it.
    case noQRCodeFound
    /// The supplied data could not be decoded into a valid image.
    case unreadableImage
}

/// Pure, off-main-thread QR code decoder optimized for real-world pairing screenshots
/// (including dark-mode terminal screenshots with inverted modules, high-resolution tall
/// phone screenshots, and images containing multiple QR codes).
nonisolated public enum QRImageDecoder {
    private static let maxDecodeEdge: CGFloat = 2400
    private static let pairingPrefixes = ["agy://pair?", "multigravity://pair?", "antigravity://pair?"]

    /// Decodes QR codes from raw image bytes (PNG, JPEG, HEIC, WebP, etc.).
    nonisolated public static func decodeQRCodes(from data: Data) -> QRImageDecodeOutcome {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil) else {
            return .unreadableImage
        }

        let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any]
        let pixelWidth = (properties?[kCGImagePropertyPixelWidth] as? NSNumber)?.doubleValue ?? 0
        let pixelHeight = (properties?[kCGImagePropertyPixelHeight] as? NSNumber)?.doubleValue ?? 0
        let rawOrientation = (properties?[kCGImagePropertyOrientation] as? NSNumber)?.uint32Value
        let orientation = rawOrientation.flatMap(CGImagePropertyOrientation.init(rawValue:)) ?? .up

        let cgImage: CGImage?
        let effectiveOrientation: CGImagePropertyOrientation
        if max(pixelWidth, pixelHeight) > Double(maxDecodeEdge) {
            let options: [CFString: Any] = [
                kCGImageSourceCreateThumbnailFromImageAlways: true,
                kCGImageSourceCreateThumbnailWithTransform: true,
                kCGImageSourceShouldCacheImmediately: true,
                kCGImageSourceThumbnailMaxPixelSize: Int(maxDecodeEdge)
            ]
            cgImage = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary)
            effectiveOrientation = .up
        } else {
            let options: [CFString: Any] = [
                kCGImageSourceShouldCacheImmediately: true
            ]
            cgImage = CGImageSourceCreateImageAtIndex(source, 0, options as CFDictionary)
            effectiveOrientation = orientation
        }

        guard let cgImage else {
            return .unreadableImage
        }
        return decodeQRCodes(from: cgImage, orientation: effectiveOrientation)
    }

    /// Decodes QR codes from an already-loaded `CGImage`.
    nonisolated public static func decodeQRCodes(
        from cgImage: CGImage,
        orientation: CGImagePropertyOrientation = .up
    ) -> QRImageDecodeOutcome {
        let rawCI = CIImage(cgImage: cgImage)
        let upright = (orientation == .up) ? rawCI : rawCI.oriented(orientation)
        return decodeQRCodes(from: upright)
    }

    nonisolated static func containsPairingScheme(_ payload: String) -> Bool {
        let lower = payload.lowercased()
        return pairingPrefixes.contains { lower.contains($0) }
    }

    nonisolated private static func decodeQRCodes(from uprightImage: CIImage) -> QRImageDecodeOutcome {
        let extent = uprightImage.extent
        guard extent.width >= 8, extent.height >= 8 else {
            return .unreadableImage
        }

        var candidates: [String] = []
        var seen = Set<String>()

        func collect(_ found: [String]) -> Bool {
            for raw in found {
                let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
                guard !trimmed.isEmpty, seen.insert(trimmed).inserted else { continue }
                candidates.append(trimmed)
                if containsPairingScheme(trimmed) {
                    return true
                }
            }
            return false
        }

        // Pass 1: Vision barcode detector on original upright image (fastest & handles most screenshots).
        if collect(detectWithVision(uprightImage)) {
            return .detected(prioritizePairingPayloads(candidates))
        }

        // Pass 2: Inverted colors for dark-mode terminal screenshots (white modules on black background).
        let inverted = applyColorInvert(to: uprightImage)
        if let inverted, collect(detectWithVision(inverted)) {
            return .detected(prioritizePairingPayloads(candidates))
        }

        // Pass 3: High-contrast monochrome (handles low-contrast dark themes like Solarized/Nord/Dracula).
        if let mono = applyHighContrastMono(to: uprightImage) {
            if collect(detectWithVision(mono)) {
                return .detected(prioritizePairingPayloads(candidates))
            }
            if let invertedMono = applyColorInvert(to: mono), collect(detectWithVision(invertedMono)) {
                return .detected(prioritizePairingPayloads(candidates))
            }
        }

        // Pass 4: CoreImage CIDetector fallback (crisp synthetic PNGs or edge cases Vision skips).
        let ciContext = CIContext(options: [.useSoftwareRenderer: false])
        if collect(detectWithCIDetector(uprightImage, context: ciContext)) {
            return .detected(prioritizePairingPayloads(candidates))
        }
        if let inverted, collect(detectWithCIDetector(inverted, context: ciContext)) {
            return .detected(prioritizePairingPayloads(candidates))
        }

        // Pass 5: Overlapping tiles for tall/wide screenshots where the QR occupies a small region.
        let longer = max(extent.width, extent.height)
        let shorter = max(1, min(extent.width, extent.height))
        if longer / shorter >= 1.45 || longer >= 1400 {
            for crop in overlappingTiles(for: extent) {
                let tile = uprightImage.cropped(to: crop)
                if collect(detectWithVision(tile)) {
                    return .detected(prioritizePairingPayloads(candidates))
                }
                if let invTile = applyColorInvert(to: tile), collect(detectWithVision(invTile)) {
                    return .detected(prioritizePairingPayloads(candidates))
                }
            }
        }

        guard !candidates.isEmpty else {
            return .noQRCodeFound
        }
        return .detected(prioritizePairingPayloads(candidates))
    }

    nonisolated private static func detectWithVision(_ image: CIImage) -> [String] {
        let request = VNDetectBarcodesRequest()
        request.symbologies = [.qr]
        let handler = VNImageRequestHandler(ciImage: image, options: [:])
        do {
            try handler.perform([request])
        } catch {
            return []
        }
        guard let observations = request.results else {
            return []
        }
        return observations.compactMap { $0.payloadStringValue }
    }

    nonisolated private static func detectWithCIDetector(_ image: CIImage, context: CIContext) -> [String] {
        guard let detector = CIDetector(
            ofType: CIDetectorTypeQRCode,
            context: context,
            options: [CIDetectorAccuracy: CIDetectorAccuracyHigh]
        ) else {
            return []
        }
        return detector.features(in: image).compactMap { ($0 as? CIQRCodeFeature)?.messageString }
    }

    nonisolated private static func applyColorInvert(to image: CIImage) -> CIImage? {
        guard let filter = CIFilter(name: "CIColorInvert") else { return nil }
        filter.setValue(image, forKey: kCIInputImageKey)
        return filter.outputImage
    }

    nonisolated private static func applyHighContrastMono(to image: CIImage) -> CIImage? {
        guard let filter = CIFilter(name: "CIColorControls") else { return nil }
        filter.setValue(image, forKey: kCIInputImageKey)
        filter.setValue(0.0, forKey: kCIInputSaturationKey)
        filter.setValue(2.0, forKey: kCIInputContrastKey)
        filter.setValue(0.0, forKey: kCIInputBrightnessKey)
        return filter.outputImage
    }

    nonisolated private static func overlappingTiles(for extent: CGRect) -> [CGRect] {
        let offsets: [CGFloat] = [0.0, 0.225, 0.45]
        let fraction: CGFloat = 0.55
        if extent.height >= extent.width {
            let tileH = (extent.height * fraction).rounded(.down)
            return offsets.map { offset in
                CGRect(
                    x: extent.minX,
                    y: extent.minY + (extent.height * offset).rounded(.down),
                    width: extent.width,
                    height: min(tileH, extent.maxY - (extent.minY + (extent.height * offset).rounded(.down)))
                )
            }
        } else {
            let tileW = (extent.width * fraction).rounded(.down)
            return offsets.map { offset in
                CGRect(
                    x: extent.minX + (extent.width * offset).rounded(.down),
                    y: extent.minY,
                    width: min(tileW, extent.maxX - (extent.minX + (extent.width * offset).rounded(.down))),
                    height: extent.height
                )
            }
        }
    }

    nonisolated static func prioritizePairingPayloads(_ payloads: [String]) -> [String] {
        let pairing = payloads.filter { containsPairingScheme($0) }
        let others = payloads.filter { !containsPairingScheme($0) }
        return pairing + others
    }
}
