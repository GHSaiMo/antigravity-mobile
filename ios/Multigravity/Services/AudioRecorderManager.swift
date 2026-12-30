import Foundation
import Observation
import AVFoundation
#if canImport(UIKit)
import UIKit
#endif

extension Notification.Name {
    public static let audioRecordingDidFinishFromLiveActivity = Notification.Name("audioRecordingDidFinishFromLiveActivity")
}

private final class UncheckedAudioRecorderTransfer: @unchecked Sendable {
    let recorder: AVAudioRecorder
    init(_ recorder: AVAudioRecorder) {
        self.recorder = recorder
    }
}

@Observable
@MainActor
public final class AudioRecorderManager: NSObject, AVAudioRecorderDelegate {
    public static let shared = AudioRecorderManager()
    
    public var isRecording: Bool = false
    public var isPaused: Bool = false
    public var isRecordingOrStarting: Bool { isRecording || isStartingRecording }
    public var duration: TimeInterval = 0
    public var soundLevels: [CGFloat] = Array(repeating: 0.12, count: 16)
    
    public var currentCascadeId: String = ""
    public var currentConversationTitle: String = ""
    public var recordingStartDate: Date?
    
    public struct PendingLiveRecording: Sendable {
        public let url: URL
        public let sendImmediately: Bool
        public let cascadeId: String
    }
    public var pendingLiveRecording: PendingLiveRecording?
    
    @ObservationIgnored private var audioRecorder: AVAudioRecorder?
    @ObservationIgnored private var timer: Timer?
    @ObservationIgnored private var currentFileURL: URL?
    @ObservationIgnored private var currentActionToken: String?
    @ObservationIgnored private var isStartingRecording: Bool = false
    @ObservationIgnored private var isResumingRecording: Bool = false
    @ObservationIgnored private var startGeneration: UInt64 = 0
    @ObservationIgnored nonisolated private let audioSessionQueue = DispatchQueue(
        label: "com.multigravity.audio-recorder.session",
        qos: .userInitiated
    )
    
    public override init() {
        super.init()
        #if canImport(UIKit)
        NotificationCenter.default.addObserver(
            forName: UIApplication.didEnterBackgroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.pauseForBackgroundIfNeeded()
            }
        }
        #endif
        NotificationCenter.default.addObserver(
            forName: AVAudioSession.interruptionNotification,
            object: AVAudioSession.sharedInstance(),
            queue: .main
        ) { [weak self] note in
            let typeRaw = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
            MainActor.assumeIsolated {
                self?.handleAudioSessionInterruption(typeRaw: typeRaw)
            }
        }
    }

    private func handleAudioSessionInterruption(typeRaw: UInt?) {
        guard let typeRaw, let type = AVAudioSession.InterruptionType(rawValue: typeRaw) else { return }
        if type == .began {
            pauseForBackgroundIfNeeded()
        }
    }

    private func pauseForBackgroundIfNeeded() {
        if isStartingRecording && !isRecording {
            startGeneration &+= 1
            isStartingRecording = false
            return
        }
        if isResumingRecording {
            startGeneration &+= 1
            isResumingRecording = false
        }
        guard isRecording, !isPaused, let recorder = audioRecorder else { return }
        if recorder.isRecording {
            duration = max(duration, recorder.currentTime)
            recorder.pause()
        }
        timer?.invalidate()
        timer = nil
        isPaused = true
        ActivityManager.shared.updateRecordingActivity(isPaused: true, pausedDuration: duration)
    }
    
    public func startRecording(
        cascadeId: String = "",
        conversationTitle: String = "",
        completion: @escaping (Bool) -> Void
    ) {
        guard !isRecording, !isStartingRecording else {
            completion(true)
            return
        }
        self.currentCascadeId = cascadeId
        self.currentConversationTitle = conversationTitle
        self.isStartingRecording = true
        self.startGeneration &+= 1
        let gen = self.startGeneration
        
        let session = AVAudioSession.sharedInstance()
        let handlePermission: @Sendable (Bool) -> Void = { [weak self] allowed in
            DispatchQueue.main.async {
                guard let self, self.startGeneration == gen else {
                    completion(allowed)
                    return
                }
                if allowed {
                    self.beginRecording(generation: gen)
                    completion(true)
                } else {
                    self.isStartingRecording = false
                    completion(false)
                }
            }
        }
        if #available(iOS 17.0, *) {
            AVAudioApplication.requestRecordPermission(completionHandler: handlePermission)
        } else {
            session.requestRecordPermission(handlePermission)
        }
    }
    
    private static let recordingFilenameDateFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyyMMdd_HHmmss"
        return formatter
    }()

    private nonisolated static func deactivateOwnedSessionIfMatching(_ session: AVAudioSession = .sharedInstance()) {
        let shouldDeactivate = AudioInputSessionPolicy.shouldDeactivateOwnedSession(
            ownedCategory: .playAndRecord,
            ownedMode: .default,
            currentCategory: session.category.policyKind,
            currentMode: session.mode.policyKind
        )
        if shouldDeactivate {
            try? session.setActive(false, options: .notifyOthersOnDeactivation)
        }
    }

    private func beginRecording(generation gen: UInt64) {
        let tempDir = FileManager.default.temporaryDirectory
        let prefix = String(localized: "录音_")
        let uniqueSuffix = String(UUID().uuidString.prefix(6)).lowercased()
        let fileName = "\(prefix)\(Self.recordingFilenameDateFormatter.string(from: Date()))_\(uniqueSuffix).m4a"
        let fileURL = tempDir.appendingPathComponent(fileName)
        let queue = self.audioSessionQueue

        // Offload blocking CoreAudio / AVAudioSession / AVAudioRecorder activation off the Main Thread
        // so Bluetooth HFP route negotiation or CoreAudio HAL stalls never freeze the UI or trigger 0x8badf00d.
        queue.async { [weak self] in
            let session = AVAudioSession.sharedInstance()
            let settings: [String: Any] = [
                AVFormatIDKey: Int(kAudioFormatMPEG4AAC),
                AVSampleRateKey: 44100.0,
                AVNumberOfChannelsKey: 1,
                AVEncoderAudioQualityKey: AVAudioQuality.high.rawValue,
                AVEncoderBitRateKey: 64000
            ]
            do {
                try session.setCategory(.playAndRecord, mode: .default, options: [.defaultToSpeaker, .allowBluetoothHFP])
                try session.setActive(true)
                let recorder = try AVAudioRecorder(url: fileURL, settings: settings)
                recorder.isMeteringEnabled = true
                guard recorder.record() else {
                    try? FileManager.default.removeItem(at: fileURL)
                    Self.deactivateOwnedSessionIfMatching(session)
                    DispatchQueue.main.async {
                        guard let self, self.startGeneration == gen else { return }
                        self.isStartingRecording = false
                    }
                    return
                }
                let transfer = UncheckedAudioRecorderTransfer(recorder)
                DispatchQueue.main.async {
                    #if canImport(UIKit)
                    let isBackgrounded = UIApplication.shared.applicationState == .background
                    #else
                    let isBackgrounded = false
                    #endif
                    guard let self, self.startGeneration == gen, !isBackgrounded else {
                        if let self, self.startGeneration == gen {
                            self.isStartingRecording = false
                        }
                        queue.async {
                            transfer.recorder.stop()
                            try? FileManager.default.removeItem(at: fileURL)
                            Self.deactivateOwnedSessionIfMatching()
                        }
                        return
                    }
                    let activeRecorder = transfer.recorder
                    activeRecorder.delegate = self
                    let sessionToken = UUID().uuidString.replacingOccurrences(of: "-", with: "").lowercased()
                    self.currentFileURL = fileURL
                    self.currentActionToken = sessionToken
                    self.audioRecorder = activeRecorder
                    self.isStartingRecording = false
                    self.isRecording = true
                    self.isPaused = false
                    self.duration = 0
                    self.soundLevels = Array(repeating: 0.12, count: 16)
                    self.recordingStartDate = Date()

                    // 启动灵动岛与锁屏实时活动
                    ActivityManager.shared.startRecordingActivity(
                        cascadeId: self.currentCascadeId,
                        title: self.currentConversationTitle,
                        startDate: self.recordingStartDate ?? Date(),
                        actionToken: sessionToken
                    )

                    NotificationCenter.default.post(name: .conversationDraftChanged, object: self.currentCascadeId)
                    self.startMonitoring()
                }
            } catch {
                print("Failed to record audio: \(error)")
                try? FileManager.default.removeItem(at: fileURL)
                Self.deactivateOwnedSessionIfMatching(session)
                DispatchQueue.main.async {
                    guard let self, self.startGeneration == gen else { return }
                    self.isStartingRecording = false
                }
            }
        }
    }
    
    private func startMonitoring() {
        timer?.invalidate()
        timer = Timer.scheduledTimer(withTimeInterval: 0.05, repeats: true) { [weak self] _ in
            MainActor.assumeIsolated {
                guard let self = self, let recorder = self.audioRecorder, recorder.isRecording else { return }
                self.duration = recorder.currentTime
                recorder.updateMeters()
                let power = recorder.averagePower(forChannel: 0) // range -160 to 0 dB
                let clamped = max(-50.0, min(0.0, Double(power)))
                let normalized = CGFloat((clamped + 50.0) / 50.0) // 0.0 ~ 1.0
                let target = max(0.12, normalized)

                var levels = self.soundLevels
                levels.removeFirst()
                levels.append(target)
                self.soundLevels = levels
            }
        }
    }
    
    public func togglePause() {
        guard let recorder = audioRecorder else { return }
        if recorder.isRecording {
            startGeneration &+= 1
            isResumingRecording = false
            recorder.pause()
            timer?.invalidate()
            timer = nil
            isPaused = true
            ActivityManager.shared.updateRecordingActivity(isPaused: true, pausedDuration: duration)
        } else {
            guard !isResumingRecording else { return }
            isResumingRecording = true
            let gen = startGeneration
            let transfer = UncheckedAudioRecorderTransfer(recorder)
            let queue = audioSessionQueue
            queue.async { [weak self] in
                let session = AVAudioSession.sharedInstance()
                var activated = false
                do {
                    try session.setActive(true)
                    activated = true
                } catch {
                    print("Failed to reactivate audio session: \(error)")
                }
                let started = activated && transfer.recorder.record()
                if activated && !started {
                    Self.deactivateOwnedSessionIfMatching(session)
                }
                DispatchQueue.main.async {
                    guard let self else {
                        if started {
                            queue.async {
                                transfer.recorder.pause()
                                Self.deactivateOwnedSessionIfMatching()
                            }
                        }
                        return
                    }
                    self.isResumingRecording = false
                    guard self.startGeneration == gen, self.audioRecorder === transfer.recorder else {
                        if started {
                            queue.async {
                                transfer.recorder.pause()
                                Self.deactivateOwnedSessionIfMatching()
                            }
                        }
                        return
                    }
                    guard started else {
                        self.isPaused = true
                        ActivityManager.shared.updateRecordingActivity(isPaused: true, pausedDuration: self.duration)
                        return
                    }
                    self.isPaused = false
                    self.startMonitoring()
                    ActivityManager.shared.updateRecordingActivity(isPaused: false, pausedDuration: self.duration)
                }
            }
        }
    }
    
    public func stopRecording() -> URL? {
        let finishedCascadeId = self.currentCascadeId
        let finishedFileURL = self.currentFileURL
        self.currentFileURL = nil
        self.currentActionToken = nil
        startGeneration &+= 1
        isStartingRecording = false
        isResumingRecording = false
        timer?.invalidate()
        timer = nil
        audioRecorder?.stop()
        audioRecorder = nil
        isRecording = false
        isPaused = false
        ActivityManager.shared.endRecordingActivity()
        audioSessionQueue.async {
            Self.deactivateOwnedSessionIfMatching()
        }
        NotificationCenter.default.post(name: .conversationDraftChanged, object: finishedCascadeId)
        return finishedFileURL
    }
    
    public func cancelRecording() {
        let canceledCascadeId = self.currentCascadeId
        startGeneration &+= 1
        isStartingRecording = false
        isResumingRecording = false
        timer?.invalidate()
        timer = nil
        let oldRecorder = audioRecorder
        audioRecorder = nil
        let oldFileURL = currentFileURL
        currentFileURL = nil
        currentActionToken = nil
        isRecording = false
        isPaused = false
        ActivityManager.shared.endRecordingActivity()
        let transfer = oldRecorder.map(UncheckedAudioRecorderTransfer.init)
        audioSessionQueue.async {
            transfer?.recorder.stop()
            if let url = oldFileURL {
                try? FileManager.default.removeItem(at: url)
            }
            Self.deactivateOwnedSessionIfMatching()
        }
        NotificationCenter.default.post(name: .conversationDraftChanged, object: canceledCascadeId)
    }
    
    private static func constantTimeEquals(_ lhs: String, _ rhs: String) -> Bool {
        let a = Array(lhs.utf8)
        let b = Array(rhs.utf8)
        guard a.count == b.count else { return false }
        var diff: UInt8 = 0
        for i in 0..<a.count {
            diff |= a[i] ^ b[i]
        }
        return diff == 0
    }

    public func finishRecordingFromLiveActivity(
        sendImmediately: Bool,
        targetCascadeId: String,
        actionToken: String? = nil
    ) -> URL? {
        guard isRecording else { return nil }
        guard let expectedToken = currentActionToken,
              !expectedToken.isEmpty,
              let providedToken = actionToken,
              !providedToken.isEmpty,
              Self.constantTimeEquals(expectedToken, providedToken) else {
            return nil
        }
        if !self.currentCascadeId.isEmpty && !targetCascadeId.isEmpty && targetCascadeId != self.currentCascadeId {
            return nil
        }
        let cascadeId = !targetCascadeId.isEmpty ? targetCascadeId : self.currentCascadeId
        guard let fileURL = stopRecording() else { return nil }
        
        self.pendingLiveRecording = PendingLiveRecording(
            url: fileURL,
            sendImmediately: sendImmediately,
            cascadeId: cascadeId
        )
        
        NotificationCenter.default.post(
            name: .audioRecordingDidFinishFromLiveActivity,
            object: nil,
            userInfo: [
                "url": fileURL,
                "sendImmediately": sendImmediately,
                "cascadeId": cascadeId
            ]
        )
        return fileURL
    }
}
