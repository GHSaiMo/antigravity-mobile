import Foundation
import ActivityKit
import UIKit

// MARK: - Off-MainActor ActivityKit Bridge Types

nonisolated struct SendableDismissalPolicy: @unchecked Sendable {
    let value: ActivityUIDismissalPolicy
}

nonisolated struct UncheckedActivityBox<Attributes: ActivityAttributes>: @unchecked Sendable {
    let activity: Activity<Attributes>
}

nonisolated struct UncheckedAuthInfoBox: @unchecked Sendable {
    let info: ActivityAuthorizationInfo
}

nonisolated struct AgentActivitySnapshot: Sendable, Equatable {
    let activityId: String
    let cascadeId: String
    let gatewayId: String?
    let attributesTitle: String
    let contentState: AgentActivityAttributes.ContentState
    let isActive: Bool // true for .active, false for .stale

    nonisolated static func rank(_ lhs: AgentActivitySnapshot, _ rhs: AgentActivitySnapshot) -> Bool {
        if lhs.isActive != rhs.isActive {
            return lhs.isActive
        }
        if lhs.contentState.lastUpdated != rhs.contentState.lastUpdated {
            return lhs.contentState.lastUpdated > rhs.contentState.lastUpdated
        }
        if lhs.contentState.stepCount != rhs.contentState.stepCount {
            return lhs.contentState.stepCount > rhs.contentState.stepCount
        }
        return lhs.activityId < rhs.activityId
    }

    nonisolated func updatingContentState(_ newState: AgentActivityAttributes.ContentState) -> AgentActivitySnapshot {
        AgentActivitySnapshot(
            activityId: activityId,
            cascadeId: cascadeId,
            gatewayId: gatewayId,
            attributesTitle: attributesTitle,
            contentState: newState,
            isActive: isActive
        )
    }
}

nonisolated struct AgentActivityEntry: Sendable {
    let snapshot: AgentActivitySnapshot
    let tokenHex: String?
}

nonisolated struct RecordingActivitySnapshot: Sendable, Equatable {
    let activityId: String
    let cascadeId: String
    let contentState: AudioRecordingActivityAttributes.ContentState
    let isActive: Bool

    nonisolated func updatingContentState(_ newState: AudioRecordingActivityAttributes.ContentState) -> RecordingActivitySnapshot {
        RecordingActivitySnapshot(
            activityId: activityId,
            cascadeId: cascadeId,
            contentState: newState,
            isActive: isActive
        )
    }
}

nonisolated struct ReconcileSnapshotResult: Sendable {
    let targetCascadeId: String?
    let winnersByCascade: [String: AgentActivityEntry]
    let recordingSnapshot: RecordingActivitySnapshot?
    let isAuthorized: Bool
}

nonisolated struct AgentScanRecord: Sendable {
    let box: UncheckedActivityBox<AgentActivityAttributes>
    let snapshot: AgentActivitySnapshot
    let tokenHex: String?
}

nonisolated struct RecordingScanRecord: Sendable {
    let box: UncheckedActivityBox<AudioRecordingActivityAttributes>
    let snapshot: RecordingActivitySnapshot
}

nonisolated struct FullReconcileScanOutcome: Sendable {
    let isAuthorized: Bool
    let winners: [AgentScanRecord]
    let duplicates: [UncheckedActivityBox<AgentActivityAttributes>]
    let activeRecording: RecordingScanRecord?
    let aliveAgentIds: Set<String>
}

nonisolated enum StartAgentScanOutcome: Sendable {
    case disabled
    case reused(winner: AgentScanRecord, duplicates: [UncheckedActivityBox<AgentActivityAttributes>])
    case created(AgentScanRecord)
}

nonisolated enum StartRecordingScanOutcome: Sendable {
    case disabled(previous: [UncheckedActivityBox<AudioRecordingActivityAttributes>])
    case created(record: RecordingScanRecord, previous: [UncheckedActivityBox<AudioRecordingActivityAttributes>])
}

nonisolated enum SystemActivityUpdateScanOutcome: Sendable {
    case alive(winner: AgentScanRecord, duplicates: [UncheckedActivityBox<AgentActivityAttributes>])
    case ended(activityId: String, cascadeId: String, wasDismissed: Bool, replacement: AgentScanRecord?)
}

nonisolated struct EndTargetRecord: Sendable {
    let box: UncheckedActivityBox<AgentActivityAttributes>
    let activityId: String
    let cascadeId: String
    let finalTitle: String
    let stepCount: Int
    let startedAt: Date?
}

nonisolated struct DisplayPreferenceScanOutcome: Sendable {
    let agents: [(box: UncheckedActivityBox<AgentActivityAttributes>, state: AgentActivityAttributes.ContentState)]
    let recordings: [(box: UncheckedActivityBox<AudioRecordingActivityAttributes>, state: AudioRecordingActivityAttributes.ContentState)]
}

nonisolated enum BridgeCommand: Sendable {
    case startAuthObserver
    case startRemoteObservers
    case reconcile(
        targetCascadeId: String?,
        reportTokens: Bool,
        startGlobalEndAllGen: UInt64,
        startCascadeGens: [String: UInt64],
        startRecordingGen: UInt64,
        completion: CheckedContinuation<Void, Never>?
    )
    case startAgent(
        cascadeId: String,
        generation: UInt64,
        globalGen: UInt64,
        attributes: AgentActivityAttributes,
        initialState: AgentActivityAttributes.ContentState
    )
    case updateAgent(
        cascadeId: String,
        generation: UInt64,
        updateSeq: UInt64,
        state: AgentActivityAttributes.ContentState
    )
    case endAgent(
        cascadeId: String,
        generation: UInt64,
        finalStatus: String,
        summary: String,
        dismissalPolicy: SendableDismissalPolicy
    )
    case endAllAgents(
        globalGen: UInt64,
        finalStatus: String,
        summary: String,
        dismissalPolicy: SendableDismissalPolicy
    )
    case refreshDisplayPreferences
    case startRecording(
        generation: UInt64,
        attributes: AudioRecordingActivityAttributes,
        initialState: AudioRecordingActivityAttributes.ContentState
    )
    case updateRecording(
        generation: UInt64,
        updateSeq: UInt64,
        state: AudioRecordingActivityAttributes.ContentState
    )
    case endAllRecordings(
        generation: UInt64
    )
    case flushCascade(
        cascadeId: String,
        completion: CheckedContinuation<Void, Never>
    )
}

/// Runs synchronous, potentially blocking ActivityKit SDK calls (`Activity.activities`,
/// `ActivityAuthorizationInfo()`, `Activity.request`, `activity.activityState`, `activity.content`,
/// `activity.pushToken`) on a dedicated serial background `DispatchQueue` so they never execute on
/// `@MainActor` (avoiding iOS 27 `0x8BADF00D` deadlocks) and never block Swift's cooperative pool.
nonisolated final class ActivityKitSyncRunner: @unchecked Sendable {
    private let queue = DispatchQueue(label: "com.multigravity.activitykit.sync", qos: .utility)

    nonisolated func run<T: Sendable>(_ work: @escaping @Sendable () -> T) async -> T {
        await withCheckedContinuation { continuation in
            queue.async {
                continuation.resume(returning: work())
            }
        }
    }

    nonisolated func runThrowing<T: Sendable>(_ work: @escaping @Sendable () throws -> T) async throws -> T {
        try await withCheckedThrowingContinuation { continuation in
            queue.async {
                do {
                    continuation.resume(returning: try work())
                } catch {
                    continuation.resume(throwing: error)
                }
            }
        }
    }
}

nonisolated func isActivityStateAlive(_ state: ActivityState) -> Bool {
    state == .active || state == .stale
}

nonisolated func isTerminalActivityStatus(_ status: String) -> Bool {
    let up = status.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
    return up == "COMPLETED" || up == "FAILED" || up == "CANCELLED"
}

nonisolated func isZombieActivity(
    state: ActivityState,
    contentState: AgentActivityAttributes.ContentState,
    now: Date = Date()
) -> Bool {
    if state == .stale {
        return true
    }
    return LiveActivityRetentionPolicy.isExpiredTerminalZombie(
        status: contentState.status,
        lastUpdated: contentState.lastUpdated,
        now: now
    )
}

nonisolated func encodePushTokenHex(_ data: Data?) -> String? {
    guard let data, !data.isEmpty else { return nil }
    return data.map { String(format: "%02x", $0) }.joined()
}

nonisolated func makeAgentSnapshot(from activity: Activity<AgentActivityAttributes>, state: ActivityState) -> AgentActivitySnapshot {
    AgentActivitySnapshot(
        activityId: activity.id,
        cascadeId: activity.attributes.cascadeId,
        gatewayId: activity.attributes.gatewayId,
        attributesTitle: activity.attributes.conversationTitle,
        contentState: activity.content.state,
        isActive: state == .active
    )
}

nonisolated func makeRecordingSnapshot(from activity: Activity<AudioRecordingActivityAttributes>, state: ActivityState) -> RecordingActivitySnapshot {
    RecordingActivitySnapshot(
        activityId: activity.id,
        cascadeId: activity.attributes.cascadeId,
        contentState: activity.content.state,
        isActive: state == .active
    )
}

/// Confines all ActivityKit SDK handles, observers, and XPC calls strictly off `@MainActor`.
/// Commands arrive in deterministic FIFO order via `AsyncStream` (`enqueue(_:)` is non-blocking on MainActor)
/// and execute per-cascade in strict serial order so Swift actor reentrancy can never interleave
/// `start`, `update`, and `end` out of order.
actor ActivityKitBridge {
    private let syncRunner = ActivityKitSyncRunner()
    nonisolated let commandContinuation: AsyncStream<BridgeCommand>.Continuation
    private var pendingStream: AsyncStream<BridgeCommand>?
    private var commandLoopTask: Task<Void, Never>?

    private weak var manager: ActivityManager?

    private var authObserverStarted = false
    private var remoteObserversStarted = false
    private var authUpdatesTask: Task<Void, Never>?
    private var pushToStartTask: Task<Void, Never>?
    private var activityUpdatesTask: Task<Void, Never>?

    private var agentHandlesById: [String: Activity<AgentActivityAttributes>] = [:]
    private var agentPrimaryIdByCascade: [String: String] = [:]
    private var recordingHandle: Activity<AudioRecordingActivityAttributes>?
    private var endedActivityIds: Set<String> = []

    private var activityTokenTasks: [String: Task<Void, Never>] = [:]
    private var activityTokenTaskIDs: [String: UUID] = [:]
    private var activityStateTasks: [String: Task<Void, Never>] = [:]
    private var activityStateTaskIDs: [String: UUID] = [:]

    private var latestCascadeGen: [String: UInt64] = [:]
    private var latestUpdateSeqByCascade: [String: UInt64] = [:]
    private var minValidGlobalGen: UInt64 = 0

    private var latestRecordingGen: UInt64 = 0
    private var latestRecordingUpdateSeq: UInt64 = 0

    private var perCascadeTail: [String: (id: UUID, task: Task<Void, Never>)] = [:]
    private var globalEndAllTask: Task<Void, Never>?
    private var recordingTail: (id: UUID, task: Task<Void, Never>)?
    private var reconcileTail: (id: UUID, task: Task<Void, Never>)?

    init() {
        let (stream, continuation) = AsyncStream.makeStream(of: BridgeCommand.self)
        self.pendingStream = stream
        self.commandContinuation = continuation
    }

    nonisolated func start(manager: ActivityManager) {
        Task.detached(priority: .utility) { [weak self, weak manager] in
            guard let self, let manager else { return }
            await self.beginCommandLoop(manager: manager)
        }
    }

    nonisolated func enqueue(_ command: BridgeCommand) {
        commandContinuation.yield(command)
    }

    nonisolated func shutdown() {
        commandContinuation.finish()
    }

    private func beginCommandLoop(manager: ActivityManager) {
        guard let stream = pendingStream else { return }
        self.pendingStream = nil
        self.manager = manager
        commandLoopTask = Task.detached(priority: .utility) { [weak self] in
            for await command in stream {
                guard let self else { break }
                await self.dispatch(command)
            }
            await self?.cancelAllBackgroundTasks()
        }
    }

    private func cancelAllBackgroundTasks() {
        authUpdatesTask?.cancel()
        authUpdatesTask = nil
        pushToStartTask?.cancel()
        pushToStartTask = nil
        activityUpdatesTask?.cancel()
        activityUpdatesTask = nil
        for (_, t) in activityTokenTasks { t.cancel() }
        activityTokenTasks.removeAll()
        activityTokenTaskIDs.removeAll()
        for (_, t) in activityStateTasks { t.cancel() }
        activityStateTasks.removeAll()
        activityStateTaskIDs.removeAll()
    }

    // MARK: - Command Router

    private func dispatch(_ command: BridgeCommand) {
        switch command {
        case .startAuthObserver:
            startAuthObserverIfNeeded()

        case .startRemoteObservers:
            startAuthObserverIfNeeded()
            startRemoteObserversIfNeeded()

        case let .reconcile(targetCascadeId, reportTokens, startGlobalEndAllGen, startCascadeGens, startRecordingGen, completion):
            enqueueReconcileOperation { [weak self] in
                guard let self else {
                    completion?.resume()
                    return
                }
                await self.performReconcile(
                    targetCascadeId: targetCascadeId,
                    reportTokens: reportTokens,
                    startGlobalEndAllGen: startGlobalEndAllGen,
                    startCascadeGens: startCascadeGens,
                    startRecordingGen: startRecordingGen
                )
                completion?.resume()
            }

        case let .startAgent(cascadeId, generation, globalGen, attributes, initialState):
            latestCascadeGen[cascadeId] = max(latestCascadeGen[cascadeId] ?? 0, generation)
            enqueueCascadeOperation(cascadeId: cascadeId) { [weak self] in
                await self?.performStartAgent(
                    cascadeId: cascadeId,
                    generation: generation,
                    globalGen: globalGen,
                    attributes: attributes,
                    initialState: initialState
                )
            }

        case let .updateAgent(cascadeId, generation, updateSeq, state):
            latestUpdateSeqByCascade[cascadeId] = max(latestUpdateSeqByCascade[cascadeId] ?? 0, updateSeq)
            enqueueCascadeOperation(cascadeId: cascadeId) { [weak self] in
                await self?.performUpdateAgent(
                    cascadeId: cascadeId,
                    generation: generation,
                    updateSeq: updateSeq,
                    state: state
                )
            }

        case let .endAgent(cascadeId, generation, finalStatus, summary, dismissalPolicy):
            latestCascadeGen[cascadeId] = max(latestCascadeGen[cascadeId] ?? 0, generation)
            enqueueCascadeOperation(cascadeId: cascadeId) { [weak self] in
                await self?.performEndAgent(
                    cascadeId: cascadeId,
                    finalStatus: finalStatus,
                    summary: summary,
                    dismissalPolicy: dismissalPolicy
                )
            }

        case let .endAllAgents(globalGen, finalStatus, summary, dismissalPolicy):
            minValidGlobalGen = max(minValidGlobalGen, globalGen)
            let existingCascadeTails = perCascadeTail.values.map(\.task)
            let prevGlobal = globalEndAllTask
            let task = Task.detached(priority: .utility) { [weak self] in
                _ = await prevGlobal?.value
                for t in existingCascadeTails {
                    _ = await t.value
                }
                await self?.performEndAllAgents(
                    finalStatus: finalStatus,
                    summary: summary,
                    dismissalPolicy: dismissalPolicy
                )
            }
            globalEndAllTask = task

        case .refreshDisplayPreferences:
            Task.detached(priority: .utility) { [weak self] in
                await self?.performRefreshDisplayPreferences()
            }

        case let .startRecording(generation, attributes, initialState):
            latestRecordingGen = max(latestRecordingGen, generation)
            enqueueRecordingOperation { [weak self] in
                await self?.performStartRecording(
                    generation: generation,
                    attributes: attributes,
                    initialState: initialState
                )
            }

        case let .updateRecording(generation, updateSeq, state):
            latestRecordingUpdateSeq = max(latestRecordingUpdateSeq, updateSeq)
            enqueueRecordingOperation { [weak self] in
                await self?.performUpdateRecording(
                    generation: generation,
                    updateSeq: updateSeq,
                    state: state
                )
            }

        case let .endAllRecordings(generation):
            latestRecordingGen = max(latestRecordingGen, generation)
            enqueueRecordingOperation { [weak self] in
                await self?.performEndAllRecordings()
            }

        case let .flushCascade(cascadeId, completion):
            let tail = perCascadeTail[cascadeId]?.task
            let globalTask = globalEndAllTask
            Task.detached(priority: .utility) {
                _ = await globalTask?.value
                _ = await tail?.value
                completion.resume()
            }
        }
    }

    // MARK: - Serial Chain Helpers

    private func enqueueCascadeOperation(
        cascadeId: String,
        _ operation: @escaping @Sendable () async -> Void
    ) {
        let previousCascade = perCascadeTail[cascadeId]?.task
        let barrier = globalEndAllTask
        let opID = UUID()
        let next = Task.detached(priority: .utility) { [weak self] in
            _ = await barrier?.value
            _ = await previousCascade?.value
            await operation()
            await self?.clearCascadeTailIfCurrent(cascadeId: cascadeId, opID: opID)
        }
        perCascadeTail[cascadeId] = (opID, next)
    }

    private func clearCascadeTailIfCurrent(cascadeId: String, opID: UUID) {
        if perCascadeTail[cascadeId]?.id == opID {
            perCascadeTail.removeValue(forKey: cascadeId)
        }
    }

    private func enqueueRecordingOperation(
        _ operation: @escaping @Sendable () async -> Void
    ) {
        let previous = recordingTail?.task
        let opID = UUID()
        let next = Task.detached(priority: .utility) { [weak self] in
            _ = await previous?.value
            await operation()
            await self?.clearRecordingTailIfCurrent(opID: opID)
        }
        recordingTail = (opID, next)
    }

    private func clearRecordingTailIfCurrent(opID: UUID) {
        if recordingTail?.id == opID {
            recordingTail = nil
        }
    }

    private func enqueueReconcileOperation(
        _ operation: @escaping @Sendable () async -> Void
    ) {
        let previous = reconcileTail?.task
        let opID = UUID()
        let next = Task.detached(priority: .utility) { [weak self] in
            _ = await previous?.value
            await operation()
            await self?.clearReconcileTailIfCurrent(opID: opID)
        }
        reconcileTail = (opID, next)
    }

    private func clearReconcileTailIfCurrent(opID: UUID) {
        if reconcileTail?.id == opID {
            reconcileTail = nil
        }
    }

    // MARK: - System Observers (Strictly Off @MainActor)

    private func startAuthObserverIfNeeded() {
        guard !authObserverStarted else { return }
        authObserverStarted = true
        let runner = syncRunner
        authUpdatesTask = Task.detached(priority: .utility) { [weak self] in
            let (authBox, initialEnabled): (UncheckedAuthInfoBox, Bool) = await runner.run {
                let info = ActivityAuthorizationInfo()
                return (UncheckedAuthInfoBox(info: info), info.areActivitiesEnabled)
            }
            await self?.notifyAuthorizationChanged(initialEnabled)

            for await enabled in authBox.info.activityEnablementUpdates {
                if Task.isCancelled { break }
                await self?.notifyAuthorizationChanged(enabled)
            }
        }
    }

    private func startRemoteObserversIfNeeded() {
        guard !remoteObserversStarted else { return }
        remoteObserversStarted = true

        // 1. Push-to-Start token stream strictly off @MainActor (iOS 17.2+).
        if #available(iOS 17.2, *) {
            pushToStartTask = Task.detached(priority: .utility) {
                for await tokenData in Activity<AgentActivityAttributes>.pushToStartTokenUpdates {
                    if Task.isCancelled { break }
                    guard let hex = encodePushTokenHex(tokenData) else { continue }
                    await MainActor.run {
                        PushNotificationManager.shared.updateLiveActivityStartToken(hex)
                    }
                }
            }
        }

        // 2. Newly created / updated activities stream (including Push-to-Start) strictly off @MainActor.
        let runner = syncRunner
        activityUpdatesTask = Task.detached(priority: .utility) { [weak self] in
            for await activity in Activity<AgentActivityAttributes>.activityUpdates {
                if Task.isCancelled { break }
                let box = UncheckedActivityBox(activity: activity)
                let cascadeId = await runner.run { box.activity.attributes.cascadeId }
                await self?.enqueueSystemActivityUpdate(cascadeId: cascadeId, box: box)
            }
        }
    }

    private func enqueueSystemActivityUpdate(
        cascadeId: String,
        box: UncheckedActivityBox<AgentActivityAttributes>
    ) {
        enqueueCascadeOperation(cascadeId: cascadeId) { [weak self] in
            await self?.handleSystemActivityUpdate(box)
        }
    }

    private func notifyAuthorizationChanged(_ enabled: Bool) async {
        let manager = self.manager
        await MainActor.run {
            manager?.applyAuthorizationState(enabled)
        }
    }

    private func handleSystemActivityUpdate(_ box: UncheckedActivityBox<AgentActivityAttributes>) async {
        let outcome: SystemActivityUpdateScanOutcome = await syncRunner.run {
            let activity = box.activity
            let state = activity.activityState
            let cid = activity.attributes.cascadeId
            let now = Date()
            if isActivityStateAlive(state) && !isZombieActivity(state: state, contentState: activity.content.state, now: now) {
                var duplicates: [UncheckedActivityBox<AgentActivityAttributes>] = []
                let matching = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState), candidate.attributes.cascadeId == cid else { return nil }
                    if isZombieActivity(state: candidateState, contentState: candidate.content.state, now: now) {
                        duplicates.append(UncheckedActivityBox(activity: candidate))
                        return nil
                    }
                    let snap = makeAgentSnapshot(from: candidate, state: candidateState)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }
                let sorted = matching.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }
                if let winner = sorted.first {
                    duplicates.append(contentsOf: sorted.dropFirst().map(\.box))
                    return .alive(winner: winner, duplicates: duplicates)
                }
                let fallbackSnap = makeAgentSnapshot(from: activity, state: state)
                let fallback = AgentScanRecord(
                    box: box,
                    snapshot: fallbackSnap,
                    tokenHex: encodePushTokenHex(activity.pushToken)
                )
                return .alive(winner: fallback, duplicates: duplicates)
            } else {
                if isActivityStateAlive(state) {
                    Task.detached(priority: .utility) {
                        await box.activity.end(nil, dismissalPolicy: .immediate)
                    }
                }
                let replacement = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState),
                          !isZombieActivity(state: candidateState, contentState: candidate.content.state, now: now),
                          candidate.attributes.cascadeId == cid,
                          candidate.id != activity.id else { return nil }
                    let snap = makeAgentSnapshot(from: candidate, state: candidateState)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }.first
                return .ended(
                    activityId: activity.id,
                    cascadeId: cid,
                    wasDismissed: state == .dismissed,
                    replacement: replacement
                )
            }
        }

        switch outcome {
        case let .alive(winner, duplicates):
            // Ignore late activityUpdates deliveries for activities we already explicitly ended.
            guard !endedActivityIds.contains(winner.snapshot.activityId) else { return }

            let cid = winner.snapshot.cascadeId
            agentHandlesById[winner.snapshot.activityId] = winner.box.activity
            agentPrimaryIdByCascade[cid] = winner.snapshot.activityId

            for dupBox in duplicates {
                let dupId = dupBox.activity.id
                cancelObservers(for: dupId)
                agentHandlesById.removeValue(forKey: dupId)
                markEndedActivityId(dupId)
                Task.detached(priority: .utility) {
                    await dupBox.activity.end(nil, dismissalPolicy: .immediate)
                }
            }

            let manager = self.manager
            await MainActor.run {
                manager?.applySystemActivityAlive(snapshot: winner.snapshot, tokenHex: winner.tokenHex)
            }
            ensureObservers(for: winner.box, snapshot: winner.snapshot)

        case let .ended(activityId, cascadeId, wasDismissed, replacement):
            await handleObservedActivityEnded(
                activityId: activityId,
                cascadeId: cascadeId,
                wasDismissed: wasDismissed,
                replacement: replacement
            )
        }
    }

    private func ensureObservers(
        for box: UncheckedActivityBox<AgentActivityAttributes>,
        snapshot: AgentActivitySnapshot
    ) {
        observePushToken(for: box, snapshot: snapshot)
        observeStateUpdates(for: box, snapshot: snapshot)
    }

    private func observePushToken(
        for box: UncheckedActivityBox<AgentActivityAttributes>,
        snapshot: AgentActivitySnapshot
    ) {
        let activityId = snapshot.activityId
        let cascadeId = snapshot.cascadeId
        let gwId = snapshot.gatewayId
        guard activityTokenTasks[activityId] == nil else { return }

        // Keep ActivityKit pushToken read + pushTokenUpdates iteration strictly off @MainActor:
        // on iOS 27, ActivityKit bridges pushTokenUpdates through Combine + pushTokenClientQueue.sync,
        // which can AB-BA deadlock against concurrent pushTokenClientQueue callbacks if executed on Thread 0.
        let token = UUID()
        let runner = syncRunner
        let manager = self.manager
        activityTokenTaskIDs[activityId] = token
        activityTokenTasks[activityId] = Task.detached(priority: .utility) { [weak self, weak manager] in
            let initialHex = await runner.run {
                encodePushTokenHex(box.activity.pushToken)
            }
            if let hex = initialHex {
                await MainActor.run { [weak manager] in
                    manager?.applyLiveActivityToken(
                        activityId: activityId,
                        cascadeId: cascadeId,
                        gatewayId: gwId,
                        tokenHex: hex
                    )
                }
            }
            for await tokenData in box.activity.pushTokenUpdates {
                if Task.isCancelled { break }
                guard let hex = encodePushTokenHex(tokenData) else { continue }
                let stillAlive = await MainActor.run { [weak manager] () -> Bool in
                    guard let manager else { return false }
                    manager.applyLiveActivityToken(
                        activityId: activityId,
                        cascadeId: cascadeId,
                        gatewayId: gwId,
                        tokenHex: hex
                    )
                    return true
                }
                if !stillAlive { break }
            }
            await self?.clearTokenObserverIfCurrent(activityId: activityId, token: token)
        }
    }

    private func clearTokenObserverIfCurrent(activityId: String, token: UUID) {
        guard activityTokenTaskIDs[activityId] == token else { return }
        activityTokenTaskIDs.removeValue(forKey: activityId)
        activityTokenTasks.removeValue(forKey: activityId)
    }

    private func observeStateUpdates(
        for box: UncheckedActivityBox<AgentActivityAttributes>,
        snapshot: AgentActivitySnapshot
    ) {
        let activityId = snapshot.activityId
        let cascadeId = snapshot.cascadeId
        guard activityStateTasks[activityId] == nil else { return }

        let token = UUID()
        let runner = syncRunner
        activityStateTaskIDs[activityId] = token
        activityStateTasks[activityId] = Task.detached(priority: .utility) { [weak self] in
            for await state in box.activity.activityStateUpdates {
                if Task.isCancelled { break }
                if state == .ended || state == .dismissed {
                    let wasDismissed = (state == .dismissed)
                    let replacement: AgentScanRecord? = await runner.run {
                        let now = Date()
                        return Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                            let candidateState = candidate.activityState
                            guard isActivityStateAlive(candidateState),
                                  !isZombieActivity(state: candidateState, contentState: candidate.content.state, now: now),
                                  candidate.attributes.cascadeId == cascadeId,
                                  candidate.id != activityId else { return nil }
                            let snap = makeAgentSnapshot(from: candidate, state: candidateState)
                            return AgentScanRecord(
                                box: UncheckedActivityBox(activity: candidate),
                                snapshot: snap,
                                tokenHex: encodePushTokenHex(candidate.pushToken)
                            )
                        }.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }.first
                    }
                    await self?.handleObservedActivityEnded(
                        activityId: activityId,
                        cascadeId: cascadeId,
                        wasDismissed: wasDismissed,
                        replacement: replacement
                    )
                    break
                }
            }
            await self?.clearStateObserverIfCurrent(activityId: activityId, token: token)
        }
    }

    private func clearStateObserverIfCurrent(activityId: String, token: UUID) {
        guard activityStateTaskIDs[activityId] == token else { return }
        activityStateTaskIDs.removeValue(forKey: activityId)
        activityStateTasks.removeValue(forKey: activityId)
    }

    private func cancelObservers(for activityId: String) {
        activityTokenTasks[activityId]?.cancel()
        activityTokenTasks.removeValue(forKey: activityId)
        activityTokenTaskIDs.removeValue(forKey: activityId)
        activityStateTasks[activityId]?.cancel()
        activityStateTasks.removeValue(forKey: activityId)
        activityStateTaskIDs.removeValue(forKey: activityId)
    }

    private func markEndedActivityId(_ activityId: String) {
        endedActivityIds.insert(activityId)
        if endedActivityIds.count > 128 {
            endedActivityIds = Set(endedActivityIds.suffix(64))
        }
    }

    private func handleObservedActivityEnded(
        activityId: String,
        cascadeId: String,
        wasDismissed: Bool,
        replacement: AgentScanRecord?
    ) async {
        cancelObservers(for: activityId)
        agentHandlesById.removeValue(forKey: activityId)
        markEndedActivityId(activityId)

        var replacementEntry: AgentActivityEntry?
        if agentPrimaryIdByCascade[cascadeId] == activityId {
            if let rep = replacement, !endedActivityIds.contains(rep.snapshot.activityId) {
                agentHandlesById[rep.snapshot.activityId] = rep.box.activity
                agentPrimaryIdByCascade[cascadeId] = rep.snapshot.activityId
                replacementEntry = AgentActivityEntry(snapshot: rep.snapshot, tokenHex: rep.tokenHex)
            } else {
                agentPrimaryIdByCascade.removeValue(forKey: cascadeId)
            }
        }

        let resolvedReplacement = replacementEntry
        let manager = self.manager
        await MainActor.run {
            manager?.applyActivityEnded(
                cascadeId: cascadeId,
                endedActivityId: activityId,
                wasDismissed: wasDismissed,
                replacement: resolvedReplacement
            )
        }

        if let rep = replacement, resolvedReplacement != nil {
            ensureObservers(for: rep.box, snapshot: rep.snapshot)
        }
    }

    // MARK: - Bridge Operations

    private func performReconcile(
        targetCascadeId: String?,
        reportTokens: Bool,
        startGlobalEndAllGen: UInt64,
        startCascadeGens: [String: UInt64],
        startRecordingGen: UInt64
    ) async {
        let scan: FullReconcileScanOutcome = await syncRunner.run {
            let isAuthorized = ActivityAuthorizationInfo().areActivitiesEnabled
            let allActivities = Activity<AgentActivityAttributes>.activities
            let now = Date()
            var aliveRecords: [AgentScanRecord] = []
            var aliveAgentIds = Set<String>()
            var zombies: [UncheckedActivityBox<AgentActivityAttributes>] = []
            for activity in allActivities {
                let state = activity.activityState
                guard isActivityStateAlive(state) else { continue }
                aliveAgentIds.insert(activity.id)
                if let targetCascadeId, activity.attributes.cascadeId != targetCascadeId {
                    continue
                }
                if isZombieActivity(state: state, contentState: activity.content.state, now: now) {
                    zombies.append(UncheckedActivityBox(activity: activity))
                    continue
                }
                let snap = makeAgentSnapshot(from: activity, state: state)
                aliveRecords.append(
                    AgentScanRecord(
                        box: UncheckedActivityBox(activity: activity),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(activity.pushToken)
                    )
                )
            }

            let grouped = Dictionary(grouping: aliveRecords, by: { $0.snapshot.cascadeId })
            var winners: [AgentScanRecord] = []
            var duplicates: [UncheckedActivityBox<AgentActivityAttributes>] = zombies
            for (_, group) in grouped {
                let sorted = group.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }
                guard let primary = sorted.first else { continue }
                winners.append(primary)
                duplicates.append(contentsOf: sorted.dropFirst().map(\.box))
            }

            var activeRecording: RecordingScanRecord?
            if targetCascadeId == nil {
                for rec in Activity<AudioRecordingActivityAttributes>.activities {
                    let recState = rec.activityState
                    if recState == .active {
                        activeRecording = RecordingScanRecord(
                            box: UncheckedActivityBox(activity: rec),
                            snapshot: makeRecordingSnapshot(from: rec, state: recState)
                        )
                        break
                    }
                }
            }

            return FullReconcileScanOutcome(
                isAuthorized: isAuthorized,
                winners: winners,
                duplicates: duplicates,
                activeRecording: activeRecording,
                aliveAgentIds: aliveAgentIds
            )
        }

        // Prune endedActivityIds that ActivityKit has already dropped.
        if targetCascadeId == nil {
            endedActivityIds = endedActivityIds.intersection(scan.aliveAgentIds)
        }

        // End duplicate activities off @MainActor.
        for dupBox in scan.duplicates {
            let dupId = dupBox.activity.id
            cancelObservers(for: dupId)
            agentHandlesById.removeValue(forKey: dupId)
            markEndedActivityId(dupId)
            Task.detached(priority: .utility) {
                await dupBox.activity.end(nil, dismissalPolicy: .immediate)
            }
        }

        let isGlobalStillCurrent = (minValidGlobalGen <= startGlobalEndAllGen)
        var winnersByCascade: [String: AgentActivityEntry] = [:]
        var observerTargets: [AgentScanRecord] = []

        if isGlobalStillCurrent {
            if targetCascadeId == nil {
                for cid in Array(agentPrimaryIdByCascade.keys) {
                    let startedGen = startCascadeGens[cid] ?? 0
                    let currentGen = latestCascadeGen[cid] ?? 0
                    if currentGen == startedGen,
                       !scan.winners.contains(where: { $0.snapshot.cascadeId == cid }) {
                        if let oldId = agentPrimaryIdByCascade.removeValue(forKey: cid) {
                            cancelObservers(for: oldId)
                            agentHandlesById.removeValue(forKey: oldId)
                        }
                    }
                }
            }

            for winner in scan.winners {
                let cid = winner.snapshot.cascadeId
                guard !endedActivityIds.contains(winner.snapshot.activityId) else { continue }
                let startedGen = startCascadeGens[cid] ?? 0
                let currentGen = latestCascadeGen[cid] ?? 0
                guard currentGen == startedGen else { continue }

                agentHandlesById[winner.snapshot.activityId] = winner.box.activity
                agentPrimaryIdByCascade[cid] = winner.snapshot.activityId
                winnersByCascade[cid] = AgentActivityEntry(snapshot: winner.snapshot, tokenHex: winner.tokenHex)
                observerTargets.append(winner)
            }
        }

        if targetCascadeId == nil && latestRecordingGen == startRecordingGen {
            recordingHandle = scan.activeRecording?.box.activity
        }

        let result = ReconcileSnapshotResult(
            targetCascadeId: targetCascadeId,
            winnersByCascade: winnersByCascade,
            recordingSnapshot: scan.activeRecording?.snapshot,
            isAuthorized: scan.isAuthorized
        )

        let manager = self.manager
        await MainActor.run {
            manager?.applyReconcileResult(
                result,
                reportTokens: reportTokens,
                startGlobalEndAllGen: startGlobalEndAllGen,
                startCascadeGens: startCascadeGens,
                startRecordingGen: startRecordingGen
            )
        }

        for target in observerTargets {
            ensureObservers(for: target.box, snapshot: target.snapshot)
        }
    }

    private func performStartAgent(
        cascadeId: String,
        generation: UInt64,
        globalGen: UInt64,
        attributes: AgentActivityAttributes,
        initialState: AgentActivityAttributes.ContentState
    ) async {
        func isStillValid() -> Bool {
            (latestCascadeGen[cascadeId] ?? 0) == generation && globalGen >= minValidGlobalGen
        }

        guard isStillValid() else {
            let manager = self.manager
            await MainActor.run {
                manager?.applyStartCancelled(cascadeId: cascadeId, generation: generation)
            }
            return
        }

        let outcome: StartAgentScanOutcome
        do {
            outcome = try await syncRunner.runThrowing {
                guard ActivityAuthorizationInfo().areActivitiesEnabled else {
                    return .disabled
                }
                // Guard against cold-start races (e.g. an existing Push-to-Start Live Activity already exists),
                // while discarding any .stale or expired-terminal zombie activities instead of reusing them.
                let now = Date()
                var zombies: [UncheckedActivityBox<AgentActivityAttributes>] = []
                let existing = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let state = candidate.activityState
                    guard isActivityStateAlive(state), candidate.attributes.cascadeId == cascadeId else { return nil }
                    if isZombieActivity(state: state, contentState: candidate.content.state, now: now) {
                        zombies.append(UncheckedActivityBox(activity: candidate))
                        return nil
                    }
                    let snap = makeAgentSnapshot(from: candidate, state: state)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }

                if let winner = existing.first {
                    return .reused(winner: winner, duplicates: zombies + existing.dropFirst().map(\.box))
                }
                for zombie in zombies {
                    Task.detached(priority: .utility) {
                        await zombie.activity.end(nil, dismissalPolicy: .immediate)
                    }
                }

                let activity = try Activity.request(
                    attributes: attributes,
                    content: .init(state: initialState, staleDate: nil),
                    pushType: .token
                )
                let state = activity.activityState
                let snap = makeAgentSnapshot(from: activity, state: state)
                let record = AgentScanRecord(
                    box: UncheckedActivityBox(activity: activity),
                    snapshot: snap,
                    tokenHex: encodePushTokenHex(activity.pushToken)
                )
                return .created(record)
            }
        } catch {
            print("[LiveActivity] Failed to start for \(cascadeId): \(error)")
            let manager = self.manager
            await MainActor.run {
                manager?.applyStartFailed(cascadeId: cascadeId, generation: generation, globalGen: globalGen)
            }
            return
        }

        switch outcome {
        case .disabled:
            let manager = self.manager
            await MainActor.run {
                manager?.applyAuthorizationState(false)
                manager?.applyStartFailed(cascadeId: cascadeId, generation: generation, globalGen: globalGen)
            }

        case let .reused(winner, duplicates):
            for dupBox in duplicates {
                let dupId = dupBox.activity.id
                cancelObservers(for: dupId)
                agentHandlesById.removeValue(forKey: dupId)
                markEndedActivityId(dupId)
                Task.detached(priority: .utility) {
                    await dupBox.activity.end(nil, dismissalPolicy: .immediate)
                }
            }

            guard isStillValid() else {
                let manager = self.manager
                await MainActor.run {
                    manager?.applyStartCancelled(cascadeId: cascadeId, generation: generation)
                }
                return
            }

            agentHandlesById[winner.snapshot.activityId] = winner.box.activity
            agentPrimaryIdByCascade[cascadeId] = winner.snapshot.activityId
            await winner.box.activity.update(.init(state: initialState, staleDate: nil))

            let updatedSnapshot = winner.snapshot.updatingContentState(initialState)
            let manager = self.manager
            await MainActor.run {
                manager?.applyStartSucceeded(
                    cascadeId: cascadeId,
                    generation: generation,
                    globalGen: globalGen,
                    snapshot: updatedSnapshot,
                    tokenHex: winner.tokenHex
                )
            }
            ensureObservers(for: winner.box, snapshot: updatedSnapshot)

        case let .created(record):
            if !isStillValid() {
                // `endActivity` or `endAllActivities` arrived while Activity.request was in flight:
                // immediately tear down the newly created activity off @MainActor so it never leaks.
                markEndedActivityId(record.snapshot.activityId)
                let box = record.box
                Task.detached(priority: .utility) {
                    await box.activity.end(nil, dismissalPolicy: .immediate)
                }
                let manager = self.manager
                await MainActor.run {
                    manager?.applyStartCancelled(cascadeId: cascadeId, generation: generation)
                }
                return
            }

            agentHandlesById[record.snapshot.activityId] = record.box.activity
            agentPrimaryIdByCascade[cascadeId] = record.snapshot.activityId

            let manager = self.manager
            await MainActor.run {
                manager?.applyStartSucceeded(
                    cascadeId: cascadeId,
                    generation: generation,
                    globalGen: globalGen,
                    snapshot: record.snapshot,
                    tokenHex: record.tokenHex
                )
            }
            ensureObservers(for: record.box, snapshot: record.snapshot)
        }
    }

    private func performUpdateAgent(
        cascadeId: String,
        generation: UInt64,
        updateSeq: UInt64,
        state: AgentActivityAttributes.ContentState
    ) async {
        // Skip if superseded by a newer start/end generation or a newer queued update for the same cascade.
        guard (latestCascadeGen[cascadeId] ?? 0) == generation else { return }
        guard latestUpdateSeqByCascade[cascadeId] == updateSeq else { return }

        var targetBox: UncheckedActivityBox<AgentActivityAttributes>?
        if let primaryId = agentPrimaryIdByCascade[cascadeId], let handle = agentHandlesById[primaryId] {
            targetBox = UncheckedActivityBox(activity: handle)
        } else {
            // Fallback lookup off @MainActor (e.g. cold-start AppIntent before initial reconcile completed).
            let found: AgentScanRecord? = await syncRunner.run {
                let now = Date()
                return Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState),
                          !isZombieActivity(state: candidateState, contentState: candidate.content.state, now: now),
                          candidate.attributes.cascadeId == cascadeId else { return nil }
                    let snap = makeAgentSnapshot(from: candidate, state: candidateState)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }.first
            }
            if let found, !endedActivityIds.contains(found.snapshot.activityId),
               (latestCascadeGen[cascadeId] ?? 0) == generation {
                agentHandlesById[found.snapshot.activityId] = found.box.activity
                agentPrimaryIdByCascade[cascadeId] = found.snapshot.activityId
                targetBox = found.box
                ensureObservers(for: found.box, snapshot: found.snapshot)
            }
        }

        guard let targetBox else { return }
        let staleDate: Date? = LiveActivityRetentionPolicy.shouldRetainTerminalStatus(state.status)
            ? Date().addingTimeInterval(LiveActivityRetentionPolicy.completedRetentionSeconds + LiveActivityRetentionPolicy.terminalZombieGraceSeconds)
            : nil
        await targetBox.activity.update(.init(state: state, staleDate: staleDate))
    }

    private func performEndAgent(
        cascadeId: String,
        finalStatus: String,
        summary: String,
        dismissalPolicy: SendableDismissalPolicy
    ) async {
        let targets: [EndTargetRecord] = await syncRunner.run {
            Activity<AgentActivityAttributes>.activities.compactMap { activity -> EndTargetRecord? in
                let state = activity.activityState
                guard isActivityStateAlive(state), activity.attributes.cascadeId == cascadeId else { return nil }
                let contentState = activity.content.state
                let finalTitle = !contentState.conversationTitle.isEmpty
                    ? contentState.conversationTitle
                    : activity.attributes.conversationTitle
                return EndTargetRecord(
                    box: UncheckedActivityBox(activity: activity),
                    activityId: activity.id,
                    cascadeId: cascadeId,
                    finalTitle: finalTitle,
                    stepCount: contentState.stepCount,
                    startedAt: contentState.startedAt
                )
            }
        }

        if let trackedId = agentPrimaryIdByCascade.removeValue(forKey: cascadeId) {
            cancelObservers(for: trackedId)
            agentHandlesById.removeValue(forKey: trackedId)
            markEndedActivityId(trackedId)
        }

        await endTargetsOffMain(targets, finalStatus: finalStatus, summary: summary, dismissalPolicy: dismissalPolicy)
    }

    private func performEndAllAgents(
        finalStatus: String,
        summary: String,
        dismissalPolicy: SendableDismissalPolicy
    ) async {
        let targets: [EndTargetRecord] = await syncRunner.run {
            Activity<AgentActivityAttributes>.activities.compactMap { activity -> EndTargetRecord? in
                let state = activity.activityState
                guard isActivityStateAlive(state) else { return nil }
                let contentState = activity.content.state
                let finalTitle = !contentState.conversationTitle.isEmpty
                    ? contentState.conversationTitle
                    : activity.attributes.conversationTitle
                return EndTargetRecord(
                    box: UncheckedActivityBox(activity: activity),
                    activityId: activity.id,
                    cascadeId: activity.attributes.cascadeId,
                    finalTitle: finalTitle,
                    stepCount: contentState.stepCount,
                    startedAt: contentState.startedAt
                )
            }
        }

        for trackedId in Array(agentHandlesById.keys) {
            cancelObservers(for: trackedId)
            markEndedActivityId(trackedId)
        }
        agentHandlesById.removeAll()
        agentPrimaryIdByCascade.removeAll()

        let extraCids = Set(targets.map(\.cascadeId))
        if !extraCids.isEmpty {
            await MainActor.run {
                for cid in extraCids {
                    PushNotificationManager.shared.clearLiveActivityToken(cascadeId: cid)
                }
            }
        }

        await endTargetsOffMain(targets, finalStatus: finalStatus, summary: summary, dismissalPolicy: dismissalPolicy)
    }

    private func endTargetsOffMain(
        _ targets: [EndTargetRecord],
        finalStatus: String,
        summary: String,
        dismissalPolicy: SendableDismissalPolicy
    ) async {
        for target in targets {
            cancelObservers(for: target.activityId)
            agentHandlesById.removeValue(forKey: target.activityId)
            if agentPrimaryIdByCascade[target.cascadeId] == target.activityId {
                agentPrimaryIdByCascade.removeValue(forKey: target.cascadeId)
            }
            markEndedActivityId(target.activityId)

            let finalState = AgentActivityAttributes.ContentState(
                conversationTitle: target.finalTitle,
                status: finalStatus,
                stepCount: target.stepCount,
                latestAction: summary,
                runningTaskCount: 0,
                runningTasks: [],
                activeTaskTitle: nil,
                activeTaskCommand: nil,
                hasPendingAction: false,
                startedAt: target.startedAt,
                lastUpdated: Date()
            )
            await target.box.activity.end(
                .init(state: finalState, staleDate: nil),
                dismissalPolicy: dismissalPolicy.value
            )
        }
    }

    private func performRefreshDisplayPreferences() async {
        let scan: DisplayPreferenceScanOutcome = await syncRunner.run {
            let agents = Activity<AgentActivityAttributes>.activities.compactMap { activity -> (UncheckedActivityBox<AgentActivityAttributes>, AgentActivityAttributes.ContentState)? in
                // Never update .stale or terminal Live Activities here — updating with staleDate: nil
                // would revive expired/completed cards back onto the Lock Screen and Dynamic Island.
                guard activity.activityState == .active,
                      !isTerminalActivityStatus(activity.content.state.status) else { return nil }
                let current = activity.content.state
                let refreshed = AgentActivityAttributes.ContentState(
                    conversationTitle: current.conversationTitle,
                    status: current.status,
                    stepCount: current.stepCount,
                    latestAction: current.latestAction,
                    runningTaskCount: current.runningTaskCount,
                    runningTasks: current.runningTasks,
                    activeTaskTitle: current.activeTaskTitle,
                    activeTaskCommand: current.activeTaskCommand,
                    hasPendingAction: current.hasPendingAction,
                    pendingStepIndex: current.pendingStepIndex,
                    pendingActionKind: current.pendingActionKind,
                    startedAt: current.startedAt,
                    lastUpdated: current.lastUpdated.addingTimeInterval(0.001)
                )
                return (UncheckedActivityBox(activity: activity), refreshed)
            }

            let recordings = Activity<AudioRecordingActivityAttributes>.activities.compactMap { rec -> (UncheckedActivityBox<AudioRecordingActivityAttributes>, AudioRecordingActivityAttributes.ContentState)? in
                guard isActivityStateAlive(rec.activityState) else { return nil }
                let current = rec.content.state
                let refreshed = AudioRecordingActivityAttributes.ContentState(
                    recordingStartDate: current.recordingStartDate.addingTimeInterval(0.001),
                    isPaused: current.isPaused,
                    pausedDuration: current.pausedDuration,
                    conversationTitle: current.conversationTitle,
                    cascadeId: current.cascadeId,
                    actionToken: current.actionToken
                )
                return (UncheckedActivityBox(activity: rec), refreshed)
            }

            return DisplayPreferenceScanOutcome(agents: agents, recordings: recordings)
        }

        for (box, refreshed) in scan.agents {
            await box.activity.update(.init(state: refreshed, staleDate: nil))
        }
        for (box, refreshed) in scan.recordings {
            await box.activity.update(.init(state: refreshed, staleDate: nil))
        }
    }

    // MARK: - Audio Recording Bridge Operations

    private func performStartRecording(
        generation: UInt64,
        attributes: AudioRecordingActivityAttributes,
        initialState: AudioRecordingActivityAttributes.ContentState
    ) async {
        guard latestRecordingGen == generation else {
            let manager = self.manager
            await MainActor.run {
                manager?.applyRecordingStartCancelled(generation: generation)
            }
            return
        }

        let outcome: StartRecordingScanOutcome
        do {
            outcome = try await syncRunner.runThrowing {
                let previous = Activity<AudioRecordingActivityAttributes>.activities.compactMap { act -> UncheckedActivityBox<AudioRecordingActivityAttributes>? in
                    act.activityState == .active ? UncheckedActivityBox(activity: act) : nil
                }
                guard ActivityAuthorizationInfo().areActivitiesEnabled else {
                    return .disabled(previous: previous)
                }
                let activity = try Activity.request(
                    attributes: attributes,
                    content: .init(state: initialState, staleDate: nil, relevanceScore: 100.0)
                )
                let snap = makeRecordingSnapshot(from: activity, state: activity.activityState)
                let record = RecordingScanRecord(
                    box: UncheckedActivityBox(activity: activity),
                    snapshot: snap
                )
                return .created(record: record, previous: previous)
            }
        } catch {
            print("[LiveActivity] Failed to start recording activity: \(error)")
            let manager = self.manager
            await MainActor.run {
                manager?.applyRecordingStartFailed(generation: generation)
            }
            return
        }

        switch outcome {
        case let .disabled(previous):
            recordingHandle = nil
            for prevBox in previous {
                await prevBox.activity.end(nil, dismissalPolicy: .immediate)
            }
            let manager = self.manager
            await MainActor.run {
                manager?.applyAuthorizationState(false)
                manager?.applyRecordingStartFailed(generation: generation)
            }

        case let .created(record, previous):
            for prevBox in previous where prevBox.activity.id != record.snapshot.activityId {
                await prevBox.activity.end(nil, dismissalPolicy: .immediate)
            }

            if latestRecordingGen != generation {
                // Recording was stopped or restarted while Activity.request was in flight.
                await record.box.activity.end(nil, dismissalPolicy: .immediate)
                let manager = self.manager
                await MainActor.run {
                    manager?.applyRecordingStartCancelled(generation: generation)
                }
                return
            }

            recordingHandle = record.box.activity
            let manager = self.manager
            await MainActor.run {
                manager?.applyRecordingStartSucceeded(generation: generation, snapshot: record.snapshot)
            }
        }
    }

    private func performUpdateRecording(
        generation: UInt64,
        updateSeq: UInt64,
        state: AudioRecordingActivityAttributes.ContentState
    ) async {
        guard latestRecordingGen == generation else { return }
        guard latestRecordingUpdateSeq == updateSeq else { return }

        var targetBox = recordingHandle.map(UncheckedActivityBox.init)
        if targetBox == nil {
            let found: RecordingScanRecord? = await syncRunner.run {
                for rec in Activity<AudioRecordingActivityAttributes>.activities {
                    let recState = rec.activityState
                    if recState == .active {
                        return RecordingScanRecord(
                            box: UncheckedActivityBox(activity: rec),
                            snapshot: makeRecordingSnapshot(from: rec, state: recState)
                        )
                    }
                }
                return nil
            }
            if let found, latestRecordingGen == generation {
                recordingHandle = found.box.activity
                targetBox = found.box
            }
        }

        guard let targetBox else { return }
        await targetBox.activity.update(.init(state: state, staleDate: nil, relevanceScore: 100.0))
    }

    private func performEndAllRecordings() async {
        recordingHandle = nil
        let activeBoxes: [UncheckedActivityBox<AudioRecordingActivityAttributes>] = await syncRunner.run {
            Activity<AudioRecordingActivityAttributes>.activities.compactMap { act -> UncheckedActivityBox<AudioRecordingActivityAttributes>? in
                act.activityState == .active ? UncheckedActivityBox(activity: act) : nil
            }
        }
        for box in activeBoxes {
            await box.activity.end(nil, dismissalPolicy: .immediate)
        }
    }
}

