import AVFoundation
import Foundation
import Observation

/// 原生流式语音听写管理器 (/gateway/audio/dictate)
@MainActor
@Observable
public final class AudioDictationManager {
    public private(set) var isDictating = false
    public private(set) var isFinalizing = false

    private var audioEngine: AVAudioEngine?
    private var webSocketTask: GatewayWebSocketTask?
    private var isReceiving = false
    private var sessionGeneration: UInt64 = 0
    private var finalizeWaiters: [CheckedContinuation<String, Never>] = []
    private var onTranscriptUpdate: ((String) -> Void)?
    private var onError: ((String) -> Void)?

    // 句段多句累加状态机（防止停顿后新一句话冲掉前面已定稿的句子）
    private var committedText: String = ""
    private var currentInterim: String = ""

    public var currentMergedText: String {
        Self.joinText(committedText, currentInterim)
    }

    public init() {}

    public func start(
        cascadeId: String,
        baseURL: URL,
        initialText: String = "",
        onTranscriptUpdate: @escaping (String) -> Void,
        onError: @escaping (String) -> Void
    ) {
        if isDictating { return }
        if isReceiving || isFinalizing || webSocketTask != nil {
            cleanupWebSocket(expectedGeneration: sessionGeneration)
        }
        sessionGeneration &+= 1
        let activeGen = sessionGeneration

        self.committedText = initialText.trimmingCharacters(in: .whitespacesAndNewlines)
        self.currentInterim = ""

        let cid = cascadeId.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? cascadeId
        let mime = "audio/pcm;rate=16000".addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? "audio/pcm%3Brate%3D16000"
        guard let request = APIClient.shared.authorizedWebSocketRequest(
            pathAndQuery: "gateway/audio/dictate?cascadeId=\(cid)&mimeType=\(mime)",
            baseURL: baseURL
        ) else {
            onError(String(localized: "无法构建语音识别连接"))
            return
        }

        self.onTranscriptUpdate = onTranscriptUpdate
        self.onError = onError

        let session = AVAudioSession.sharedInstance()
        do {
            try session.setCategory(.playAndRecord, mode: .measurement, options: [.defaultToSpeaker, .allowBluetoothHFP])
            try session.setActive(true)
        } catch {
            onError(String(localized: "无法配置音频会话: \(error.localizedDescription)"))
            return
        }

        let engine = AVAudioEngine()
        let inputNode = engine.inputNode
        let hwFormat = inputNode.outputFormat(forBus: 0)
        guard let targetFormat = AVAudioFormat(
            commonFormat: .pcmFormatInt16,
            sampleRate: 16000,
            channels: 1,
            interleaved: true
        ) else {
            onError(String(localized: "不支持 16kHz PCM 音频格式"))
            return
        }
        guard let converter = AVAudioConverter(from: hwFormat, to: targetFormat) else {
            onError(String(localized: "音频采样率转换初始化失败"))
            return
        }

        let ws = GatewayWebSocketTask(
            request: request,
            requestTimeout: 15,
            resourceTimeout: 600
        )

        self.webSocketTask = ws
        self.audioEngine = engine
        self.isDictating = true
        self.isFinalizing = false
        self.isReceiving = true

        ws.resume()
        receiveNextMessage(generation: activeGen)

        let wsRef = ws
        inputNode.installTap(onBus: 0, bufferSize: 2048, format: hwFormat) { buffer, _ in
            let ratio = targetFormat.sampleRate / max(1.0, hwFormat.sampleRate)
            let cap = AVAudioFrameCount(max(256, Int(Double(buffer.frameLength) * ratio) + 64))
            guard let outBuf = AVAudioPCMBuffer(pcmFormat: targetFormat, frameCapacity: cap) else { return }
            var err: NSError?
            var consumed = false
            let status = converter.convert(to: outBuf, error: &err) { _, outStatus in
                if consumed {
                    outStatus.pointee = .noDataNow
                    return nil
                }
                consumed = true
                outStatus.pointee = .haveData
                return buffer
            }
            guard status != .error, err == nil, outBuf.frameLength > 0,
                  let ch = outBuf.int16ChannelData?[0] else { return }
            let byteCount = Int(outBuf.frameLength) * MemoryLayout<Int16>.size
            let data = Data(bytes: ch, count: byteCount)
            wsRef.send(.data(data)) { _ in }
        }

        do {
            try engine.start()
        } catch {
            onError(String(localized: "启动麦克风失败: \(error.localizedDescription)"))
            stop()
        }
    }

    public func stop() {
        guard isDictating || isReceiving || audioEngine != nil || webSocketTask != nil else { return }
        let gen = sessionGeneration
        stopAudioCapture()

        if let ws = webSocketTask, isReceiving {
            isFinalizing = true
            ws.send(.string("{\"type\":\"end\"}")) { [weak self] _ in
                // 保留接收窗口（绑定代际号），等待上游返回最终识别结果及 complete 标志
                DispatchQueue.main.asyncAfter(deadline: .now() + 1.5) { [weak self] in
                    self?.cleanupWebSocket(expectedGeneration: gen)
                }
            }
        } else {
            cleanupWebSocket(expectedGeneration: gen)
        }
    }

    /// 停止听写并等待最终识别片段定稿后再返回，防止点击发送时丢失末尾 1-2 个词或事后倒灌输入框。
    public func stopAndFlush(timeoutSeconds: Double = 1.6) async -> String {
        if !isDictating && !isReceiving && !isFinalizing && audioEngine == nil && webSocketTask == nil {
            return currentMergedText
        }
        let gen = sessionGeneration
        if isDictating || audioEngine != nil {
            stop()
        }
        if !isReceiving && !isFinalizing {
            return currentMergedText
        }
        return await withCheckedContinuation { continuation in
            finalizeWaiters.append(continuation)
            DispatchQueue.main.asyncAfter(deadline: .now() + timeoutSeconds) { [weak self] in
                self?.cleanupWebSocket(expectedGeneration: gen)
            }
        }
    }

    private func stopAudioCapture() {
        isDictating = false
        if let engine = audioEngine {
            engine.inputNode.removeTap(onBus: 0)
            engine.stop()
        }
        audioEngine = nil
        try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
    }

    private func cleanupWebSocket(expectedGeneration: UInt64? = nil) {
        if let expected = expectedGeneration, expected != sessionGeneration {
            return
        }
        if isDictating || audioEngine != nil {
            stopAudioCapture()
        }
        let hadActive = isReceiving || isFinalizing || webSocketTask != nil
        isReceiving = false
        isFinalizing = false
        webSocketTask?.cancel()
        webSocketTask = nil

        // 若连接关闭时仍有尚未定稿的临时文本，自动提交定稿
        if hadActive && !currentInterim.isEmpty {
            committedText = Self.joinText(committedText, currentInterim)
            currentInterim = ""
            onTranscriptUpdate?(committedText)
        }
        if !finalizeWaiters.isEmpty {
            let waiters = finalizeWaiters
            finalizeWaiters.removeAll()
            let finalOutput = committedText
            for waiter in waiters {
                waiter.resume(returning: finalOutput)
            }
        }
    }

    private func receiveNextMessage(generation gen: UInt64) {
        guard isReceiving, gen == sessionGeneration, let ws = webSocketTask else { return }
        ws.receive { [weak self] result in
            Task { @MainActor [weak self] in
                guard let s = self, s.isReceiving, gen == s.sessionGeneration else { return }
                switch result {
                case .success(let message):
                    if case .string(let text) = message {
                        s.handleServerJSON(text, generation: gen)
                    } else if case .data(let data) = message, let text = String(data: data, encoding: .utf8) {
                        s.handleServerJSON(text, generation: gen)
                    }
                    s.receiveNextMessage(generation: gen)
                case .failure(let error):
                    if s.isDictating {
                        s.onError?(String(localized: "语音识别连接中断: \(error.localizedDescription)"))
                    }
                    s.cleanupWebSocket(expectedGeneration: gen)
                }
            }
        }
    }

    private func handleServerJSON(_ raw: String, generation gen: UInt64) {
        guard gen == sessionGeneration,
              let data = raw.data(using: .utf8),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return }
        if let err = obj["error"] as? String, !err.isEmpty {
            onError?(err)
            cleanupWebSocket(expectedGeneration: gen)
            return
        }
        if let type = obj["type"] as? String, type == "complete" {
            cleanupWebSocket(expectedGeneration: gen)
            return
        }
        let direct = (obj["text"] as? String) ?? (obj["transcript"] as? String) ?? ""
        let transcriptionNested = ((obj["transcription"] as? [String: Any])?["text"] as? String) ?? ""
        let updateNested = ((obj["update"] as? [String: Any])?["text"] as? String) ?? ""
        let resolved = !direct.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? direct
            : (!transcriptionNested.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? transcriptionNested : updateNested)
        
        let isFinalDirect = obj["isFinal"] as? Bool
        let isFinalNested = (obj["transcription"] as? [String: Any])?["isFinal"] as? Bool
        let isFinal = isFinalDirect ?? isFinalNested ?? false

        if !resolved.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            if isFinal {
                // 当前句子已定稿：提交进 committedText，并清空临时区
                committedText = Self.joinText(committedText, resolved)
                currentInterim = ""
                onTranscriptUpdate?(committedText)
            } else {
                // 当前句子正在流式识别中：拼在已定稿文本后面实时预览
                currentInterim = resolved
                let merged = Self.joinText(committedText, currentInterim)
                onTranscriptUpdate?(merged)
            }
        }
    }

    private static func joinText(_ base: String, _ append: String) -> String {
        let b = base.trimmingCharacters(in: .whitespacesAndNewlines)
        let a = append.trimmingCharacters(in: .whitespacesAndNewlines)
        if b.isEmpty { return a }
        if a.isEmpty { return b }
        if base.hasSuffix(" ") || base.hasSuffix("\n") || append.hasPrefix(" ") {
            return base + append
        }
        guard let lastB = b.last, let firstA = a.first else { return "\(b) \(a)" }
        if isCJK(lastB) || isCJK(firstA) {
            return "\(b)\(a)"
        }
        return "\(b) \(a)"
    }

    private static func isCJK(_ c: Character) -> Bool {
        guard let scalar = c.unicodeScalars.first else { return false }
        let v = scalar.value
        return (v >= 0x4E00 && v <= 0x9FFF) ||
               (v >= 0x3400 && v <= 0x4DBF) ||
               (v >= 0x3000 && v <= 0x303F) ||
               (v >= 0x3040 && v <= 0x309F) || // Hiragana
               (v >= 0x30A0 && v <= 0x30FF) || // Katakana
               (v >= 0xFF00 && v <= 0xFFEF)
    }
}

/// 消息旁白语音播报播放器 (/gateway/narration + 系统 AVSpeechSynthesizer 兜底)
@MainActor
@Observable
public final class NarrationAudioPlayer: NSObject, AVAudioPlayerDelegate, AVSpeechSynthesizerDelegate {
    public private(set) var isPlaying = false
    public private(set) var statusLabel = ""

    private var audioPlayer: AVAudioPlayer?
    private var synthesizer: AVSpeechSynthesizer?
    private var playTask: Task<Void, Never>?

    public override init() {
        super.init()
    }

    public func play(text: String, baseURL: URL?) {
        let cleaned = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleaned.isEmpty else { return }
        stop()
        isPlaying = true
        statusLabel = String(localized: "正在合成语音…")

        playTask = Task {
            if let baseURL,
               let audioData = try? await APIClient.shared.synthesizeNarrationAudio(text: cleaned, baseURL: baseURL),
               !Task.isCancelled {
                do {
                    try AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio)
                    try AVAudioSession.sharedInstance().setActive(true)
                    let player = try AVAudioPlayer(data: audioData)
                    player.delegate = self
                    self.audioPlayer = player
                    self.statusLabel = String(localized: "语音播报中")
                    player.play()
                    return
                } catch {
                    // fallback to system TTS
                }
            }
            if !Task.isCancelled {
                speakWithSystemTTS(cleaned)
            }
        }
    }

    public func stop() {
        let wasActive = isPlaying || audioPlayer != nil || synthesizer != nil
        playTask?.cancel()
        playTask = nil
        audioPlayer?.stop()
        audioPlayer = nil
        synthesizer?.stopSpeaking(at: .immediate)
        synthesizer = nil
        isPlaying = false
        statusLabel = ""
        if wasActive {
            try? AVAudioSession.sharedInstance().setActive(false, options: .notifyOthersOnDeactivation)
        }
    }

    private static func preferredTTSLanguageCode() -> String {
        switch AppUILanguage.current {
        case .zhHant:
            let raw = (Locale.preferredLanguages.first ?? "").replacingOccurrences(of: "_", with: "-").lowercased()
            if raw.contains("-hk") || raw.contains("-mo") {
                return "zh-HK"
            }
            return "zh-TW"
        case .zhHans:
            return "zh-CN"
        case .ja:
            return "ja-JP"
        case .tr:
            return "tr-TR"
        case .vi:
            return "vi-VN"
        case .ko:
            return "ko-KR"
        case .ptBR:
            return "pt-BR"
        case .ru:
            return "ru-RU"
        case .es:
            return "es-ES"
        case .de:
            return "de-DE"
        case .fr:
            return "fr-FR"
        case .id:
            return "id-ID"
        case .th:
            return "th-TH"
        case .en:
            return "en-US"
        }
    }

    private func speakWithSystemTTS(_ text: String) {
        statusLabel = String(localized: "系统朗读中")
        try? AVAudioSession.sharedInstance().setCategory(.playback, mode: .spokenAudio)
        try? AVAudioSession.sharedInstance().setActive(true)
        let synth = AVSpeechSynthesizer()
        synth.delegate = self
        let utterance = AVSpeechUtterance(string: text)
        utterance.voice = AVSpeechSynthesisVoice(language: Self.preferredTTSLanguageCode())
        utterance.rate = AVSpeechUtteranceDefaultSpeechRate
        self.synthesizer = synth
        synth.speak(utterance)
    }

    nonisolated public func audioPlayerDidFinishPlaying(_ player: AVAudioPlayer, successfully flag: Bool) {
        Task { @MainActor in
            self.stop()
        }
    }

    nonisolated public func speechSynthesizer(_ synthesizer: AVSpeechSynthesizer, didFinish utterance: AVSpeechUtterance) {
        Task { @MainActor in
            self.stop()
        }
    }
}
