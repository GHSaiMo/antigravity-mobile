import AVFoundation
import Foundation
import os

nonisolated extension AudioInputSessionCategoryKind {
    var avCategory: AVAudioSession.Category {
        switch self {
        case .playAndRecord: return .playAndRecord
        case .record: return .record
        }
    }
}

nonisolated extension AudioInputSessionModeKind {
    var avMode: AVAudioSession.Mode {
        switch self {
        case .measurement: return .measurement
        case .voiceChat: return .voiceChat
        case .default: return .default
        }
    }
}

nonisolated extension AVAudioSession.Category {
    var policyKind: AudioInputSessionCategoryKind? {
        switch self {
        case .playAndRecord: return .playAndRecord
        case .record: return .record
        default: return nil
        }
    }
}

nonisolated extension AVAudioSession.Mode {
    var policyKind: AudioInputSessionModeKind? {
        switch self {
        case .measurement: return .measurement
        case .voiceChat: return .voiceChat
        case .default: return .default
        default: return nil
        }
    }
}

nonisolated extension AudioInputSessionProfile {
    var avCategoryOptions: AVAudioSession.CategoryOptions {
        var opts: AVAudioSession.CategoryOptions = []
        if category == .playAndRecord && allowDefaultToSpeaker {
            opts.insert(.defaultToSpeaker)
        }
        if allowBluetoothHFP {
            opts.insert(.allowBluetoothHFP)
        }
        if category == .playAndRecord && allowBluetoothA2DP {
            opts.insert(.allowBluetoothA2DP)
        }
        return opts
    }
}

nonisolated extension AVAudioSession {
    func inputPortSnapshots(from descriptions: [AVAudioSessionPortDescription]?) -> [AudioInputPortSnapshot] {
        (descriptions ?? []).map {
            AudioInputPortSnapshot(uid: $0.uid, portType: $0.portType.rawValue, portName: $0.portName)
        }
    }

    /// Selects the built-in microphone when the current route has no active inputs or when a
    /// fallback profile explicitly escapes a stalled Bluetooth/external accessory route.
    /// Returns `true` if `setPreferredInput` was applied successfully.
    @discardableResult
    func applyPreferredBuiltInMicIfNeeded(forceBuiltIn: Bool) -> Bool {
        let routeInputs = inputPortSnapshots(from: currentRoute.inputs)
        let availInputs = inputPortSnapshots(from: availableInputs)
        guard let targetUID = AudioInputSessionPolicy.preferredBuiltInMicUID(
            currentRouteInputs: routeInputs,
            availableInputs: availInputs,
            forceBuiltIn: forceBuiltIn
        ) else {
            return false
        }
        guard let port = availableInputs?.first(where: { $0.uid == targetUID }) else {
            return false
        }
        do {
            try setPreferredInput(port)
            return true
        } catch {
            return false
        }
    }

    func audioInputDiagnosticSummary(
        outputFormat: AVAudioFormat?,
        inputFormat: AVAudioFormat?
    ) -> String {
        let routeIns = currentRoute.inputs.map { "\($0.portType.rawValue)(\($0.portName))" }.joined(separator: ",")
        let availIns = (availableInputs ?? []).map { "\($0.portType.rawValue)(\($0.portName))" }.joined(separator: ",")
        let outStr = outputFormat.map { "\(Int($0.sampleRate))Hz/\($0.channelCount)ch" } ?? "nil"
        let inStr = inputFormat.map { "\(Int($0.sampleRate))Hz/\($0.channelCount)ch" } ?? "nil"
        let perm = AVAudioApplication.shared.recordPermission.rawValue
        let muted = AVAudioApplication.shared.isInputMuted
        return "cat=\(category.rawValue) mode=\(mode.rawValue) avail=\(isInputAvailable) sr=\(Int(sampleRate)) inCh=\(inputNumberOfChannels) routeIn=[\(routeIns)] availIn=[\(availIns)] outFmt=\(outStr) inFmt=\(inStr) perm=\(perm) appMuted=\(muted)"
    }
}

nonisolated extension AVAudioInputNode {
    func resolvedTapFormat(
        voiceProcessingEnabled: Bool,
        allowSettleRetry: Bool
    ) -> (resolution: AudioInputFormatResolution, format: AVAudioFormat?, outputFormat: AVAudioFormat, inputFormat: AVAudioFormat) {
        let outFmt = outputFormat(forBus: 0)
        let inFmt = inputFormat(forBus: 0)
        let resolution = AudioInputSessionPolicy.selectTapFormat(
            output: AudioInputFormatCandidate(sampleRate: outFmt.sampleRate, channelCount: outFmt.channelCount),
            input: AudioInputFormatCandidate(sampleRate: inFmt.sampleRate, channelCount: inFmt.channelCount),
            voiceProcessingEnabled: voiceProcessingEnabled,
            allowSettleRetry: allowSettleRetry
        )
        switch resolution {
        case .useOutputBus:
            return (resolution, outFmt, outFmt, inFmt)
        case .useInputBus:
            return (resolution, inFmt, outFmt, inFmt)
        case .needsSettleRetry, .unavailable:
            return (resolution, nil, outFmt, inFmt)
        }
    }
}

/// Multi-channel-safe PCM16 mono converter for `AVAudioEngine.inputNode` tap buffers.
/// Uses direct zero-copy `AVAudioConverter` on standard 1–2 channel inputs and seamlessly
/// downmixes >2 channel hardware formats (e.g. iPad multi-mic arrays or USB-C audio interfaces)
/// into mono Float32 before resampling so `AVAudioConverter` initialization never fails.
nonisolated final class MonoPCM16Converter {
    private let targetFormat: AVAudioFormat
    private var configuredInputFormat: AVAudioFormat?
    private var directConverter: AVAudioConverter?
    private var monoInputFormat: AVAudioFormat?
    private var monoConverter: AVAudioConverter?

    init?(from inputFormat: AVAudioFormat, to targetFormat: AVAudioFormat) {
        self.targetFormat = targetFormat
        if !configure(for: inputFormat) {
            return nil
        }
    }

    @discardableResult
    func rebuild(for inputFormat: AVAudioFormat) -> Bool {
        configure(for: inputFormat)
    }

    func reset() {
        directConverter?.reset()
        monoConverter?.reset()
    }

    private func matchesConfiguredFormat(_ format: AVAudioFormat) -> Bool {
        guard let configured = configuredInputFormat else { return false }
        return abs(configured.sampleRate - format.sampleRate) < 0.5 &&
            configured.channelCount == format.channelCount &&
            configured.commonFormat == format.commonFormat &&
            configured.isInterleaved == format.isInterleaved
    }

    private func configure(for inputFormat: AVAudioFormat) -> Bool {
        configuredInputFormat = nil
        directConverter = nil
        monoInputFormat = nil
        monoConverter = nil

        guard inputFormat.sampleRate.isFinite, inputFormat.sampleRate > 0, inputFormat.channelCount > 0 else {
            return false
        }

        if inputFormat.channelCount <= 2,
           let direct = AVAudioConverter(from: inputFormat, to: targetFormat) {
            configuredInputFormat = inputFormat
            directConverter = direct
            return true
        }

        if inputFormat.commonFormat == .pcmFormatFloat32,
           let monoFmt = AVAudioFormat(
               commonFormat: .pcmFormatFloat32,
               sampleRate: inputFormat.sampleRate,
               channels: 1,
               interleaved: false
           ),
           let conv = AVAudioConverter(from: monoFmt, to: targetFormat) {
            configuredInputFormat = inputFormat
            monoInputFormat = monoFmt
            monoConverter = conv
            return true
        }

        if let direct = AVAudioConverter(from: inputFormat, to: targetFormat) {
            configuredInputFormat = inputFormat
            directConverter = direct
            return true
        }

        return false
    }

    func convert(buffer: AVAudioPCMBuffer) -> (buffer: AVAudioPCMBuffer?, status: AVAudioConverterOutputStatus, error: NSError?) {
        guard buffer.frameLength > 0,
              buffer.format.sampleRate.isFinite,
              buffer.format.sampleRate > 0,
              buffer.format.channelCount > 0 else {
            return (nil, .error, nil)
        }

        if !matchesConfiguredFormat(buffer.format) {
            _ = configure(for: buffer.format)
        }

        let first = convertOnce(buffer: buffer)
        if first.status != .error && first.error == nil && first.buffer != nil {
            return first
        }

        // Rebuild/reset in place and retry the same buffer once so route or format transitions
        // do not drop the tap frame that triggered the converter error.
        if !configure(for: buffer.format) {
            reset()
        }
        return convertOnce(buffer: buffer)
    }

    private func convertOnce(buffer: AVAudioPCMBuffer) -> (buffer: AVAudioPCMBuffer?, status: AVAudioConverterOutputStatus, error: NSError?) {
        let sourceBuffer: AVAudioPCMBuffer
        let activeConverter: AVAudioConverter

        if let direct = directConverter {
            sourceBuffer = buffer
            activeConverter = direct
        } else if let monoFmt = monoInputFormat, let conv = monoConverter {
            guard let downmixed = Self.downmixFloat32ToMono(buffer: buffer, monoFormat: monoFmt) else {
                return (nil, .error, nil)
            }
            sourceBuffer = downmixed
            activeConverter = conv
        } else {
            return (nil, .error, nil)
        }

        let ratio = targetFormat.sampleRate / max(1.0, sourceBuffer.format.sampleRate)
        let cap = AVAudioFrameCount(max(256, Int(ceil(Double(sourceBuffer.frameLength) * ratio)) + 256))
        guard let outBuf = AVAudioPCMBuffer(pcmFormat: targetFormat, frameCapacity: cap) else {
            return (nil, .error, nil)
        }

        var err: NSError?
        var consumed = false
        let status = activeConverter.convert(to: outBuf, error: &err) { _, outStatus in
            if consumed {
                outStatus.pointee = .noDataNow
                return nil
            }
            consumed = true
            outStatus.pointee = .haveData
            return sourceBuffer
        }
        return (outBuf, status, err)
    }

    private static func downmixFloat32ToMono(
        buffer: AVAudioPCMBuffer,
        monoFormat: AVAudioFormat
    ) -> AVAudioPCMBuffer? {
        let frameCount = Int(buffer.frameLength)
        let channelCount = Int(buffer.format.channelCount)
        guard frameCount > 0, channelCount > 0,
              let monoBuf = AVAudioPCMBuffer(pcmFormat: monoFormat, frameCapacity: buffer.frameLength),
              let dst = monoBuf.floatChannelData?[0] else {
            return nil
        }
        monoBuf.frameLength = buffer.frameLength

        if buffer.format.isInterleaved {
            guard let src = buffer.floatChannelData?[0] else { return nil }
            for i in 0..<frameCount {
                dst[i] = src[i * channelCount]
            }
            return monoBuf
        }

        guard let channels = buffer.floatChannelData else { return nil }
        if channelCount == 1 {
            memcpy(dst, channels[0], frameCount * MemoryLayout<Float>.size)
            return monoBuf
        }
        if channelCount == 2 {
            let c0 = channels[0]
            let c1 = channels[1]
            for i in 0..<frameCount {
                dst[i] = (c0[i] + c1[i]) * 0.5
            }
            return monoBuf
        }

        // For >2ch devices (e.g. USB-C audio interfaces where only ch 0/1 carries a mic), average
        // only active non-silent channels so unused channels do not attenuate voice amplitude.
        var activeIndices: [Int] = []
        activeIndices.reserveCapacity(channelCount)
        for ch in 0..<channelCount {
            let ptr = channels[ch]
            var hasSignal = false
            for i in 0..<frameCount {
                if abs(ptr[i]) > 1e-6 {
                    hasSignal = true
                    break
                }
            }
            if hasSignal {
                activeIndices.append(ch)
            }
        }
        if activeIndices.isEmpty {
            memset(dst, 0, frameCount * MemoryLayout<Float>.size)
            return monoBuf
        }
        let invScale = 1.0 / Float(activeIndices.count)
        for i in 0..<frameCount {
            var sum: Float = 0
            for ch in activeIndices {
                sum += channels[ch][i]
            }
            dst[i] = sum * invScale
        }
        return monoBuf
    }
}
