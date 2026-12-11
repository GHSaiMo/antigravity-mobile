import Foundation
import ActivityKit
import UIKit

// MARK: - iOS 16.0-Safe Public Dismissal Policy

public enum ActivityDismissalPolicy: Sendable {
    case `default`
    case immediate
    case after(Date)

    @available(iOS 16.1, *)
    fileprivate var kitPolicy: ActivityUIDismissalPolicy {
        switch self {
        case .default: return .default
        case .immediate: return .immediate
        case .after(let date): return .after(date)
        }
    }
}

// MARK: - Off-MainActor ActivityKit Bridge Types

@available(iOS 16.1, *)
nonisolated private struct SendableDismissalPolicy: @unchecked Sendable {
    let value: ActivityUIDismissalPolicy
}

@available(iOS 16.1, *)
nonisolated private struct UncheckedActivityBox<Attributes: ActivityAttributes>: @unchecked Sendable {
    let activity: Activity<Attributes>
}

@available(iOS 16.1, *)
nonisolated private struct UncheckedAuthInfoBox: @unchecked Sendable {
    let info: ActivityAuthorizationInfo
}

@available(iOS 16.1, *)
nonisolated private struct AgentActivitySnapshot: Sendable, Equatable {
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

@available(iOS 16.1, *)
nonisolated private struct AgentActivityEntry: Sendable {
    let snapshot: AgentActivitySnapshot
    let tokenHex: String?
}

@available(iOS 16.1, *)
nonisolated private struct RecordingActivitySnapshot: Sendable, Equatable {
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

@available(iOS 16.1, *)
nonisolated private struct ReconcileSnapshotResult: Sendable {
    let targetCascadeId: String?
    let winnersByCascade: [String: AgentActivityEntry]
    let recordingSnapshot: RecordingActivitySnapshot?
    let isAuthorized: Bool
}

@available(iOS 16.1, *)
nonisolated private struct AgentScanRecord: Sendable {
    let box: UncheckedActivityBox<AgentActivityAttributes>
    let snapshot: AgentActivitySnapshot
    let tokenHex: String?
}

@available(iOS 16.1, *)
nonisolated private struct RecordingScanRecord: Sendable {
    let box: UncheckedActivityBox<AudioRecordingActivityAttributes>
    let snapshot: RecordingActivitySnapshot
}

@available(iOS 16.1, *)
nonisolated private struct FullReconcileScanOutcome: Sendable {
    let isAuthorized: Bool
    let winners: [AgentScanRecord]
    let duplicates: [UncheckedActivityBox<AgentActivityAttributes>]
    let activeRecording: RecordingScanRecord?
    let aliveAgentIds: Set<String>
}

@available(iOS 16.1, *)
nonisolated private enum StartAgentScanOutcome: Sendable {
    case disabled
    case reused(winner: AgentScanRecord, duplicates: [UncheckedActivityBox<AgentActivityAttributes>])
    case created(AgentScanRecord)
}

@available(iOS 16.1, *)
nonisolated private enum StartRecordingScanOutcome: Sendable {
    case disabled(previous: [UncheckedActivityBox<AudioRecordingActivityAttributes>])
    case created(record: RecordingScanRecord, previous: [UncheckedActivityBox<AudioRecordingActivityAttributes>])
}

@available(iOS 16.1, *)
nonisolated private enum SystemActivityUpdateScanOutcome: Sendable {
    case alive(winner: AgentScanRecord, duplicates: [UncheckedActivityBox<AgentActivityAttributes>])
    case ended(activityId: String, cascadeId: String, wasDismissed: Bool, replacement: AgentScanRecord?)
}

@available(iOS 16.1, *)
nonisolated private struct EndTargetRecord: Sendable {
    let box: UncheckedActivityBox<AgentActivityAttributes>
    let activityId: String
    let cascadeId: String
    let finalTitle: String
    let stepCount: Int
    let startedAt: Date?
}

@available(iOS 16.1, *)
nonisolated private struct DisplayPreferenceScanOutcome: Sendable {
    let agents: [(box: UncheckedActivityBox<AgentActivityAttributes>, state: AgentActivityAttributes.ContentState)]
    let recordings: [(box: UncheckedActivityBox<AudioRecordingActivityAttributes>, state: AudioRecordingActivityAttributes.ContentState)]
}

@available(iOS 16.1, *)
nonisolated private enum BridgeCommand: Sendable {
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
nonisolated private final class ActivityKitSyncRunner: @unchecked Sendable {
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

@available(iOS 16.1, *)
nonisolated private func isActivityStateAlive(_ state: ActivityState) -> Bool {
    if #available(iOS 16.2, *) {
        return state == .active || state == .stale
    }
    return state == .active
}

@available(iOS 16.1, *)
nonisolated private func activityContentState<A: ActivityAttributes>(of activity: Activity<A>) -> A.ContentState {
    if #available(iOS 16.2, *) {
        return activity.content.state
    }
    return activity.contentState
}

@available(iOS 16.1, *)
nonisolated private func requestActivityCompat<A: ActivityAttributes>(
    attributes: A,
    state: A.ContentState,
    pushType: PushType? = nil,
    relevanceScore: Double = 0.0
) throws -> Activity<A> {
    if #available(iOS 16.2, *) {
        return try Activity.request(
            attributes: attributes,
            content: ActivityContent(state: state, staleDate: nil, relevanceScore: relevanceScore),
            pushType: pushType
        )
    }
    return try Activity.request(
        attributes: attributes,
        contentState: state,
        pushType: pushType
    )
}

@available(iOS 16.1, *)
nonisolated private func updateActivityCompat(
    _ activity: Activity<AgentActivityAttributes>,
    state: AgentActivityAttributes.ContentState,
    relevanceScore: Double = 0.0
) async {
    if #available(iOS 16.2, *) {
        await activity.update(ActivityContent(state: state, staleDate: nil, relevanceScore: relevanceScore))
    } else {
        await activity.update(using: state)
    }
}

@available(iOS 16.1, *)
nonisolated private func updateActivityCompat(
    _ activity: Activity<AudioRecordingActivityAttributes>,
    state: AudioRecordingActivityAttributes.ContentState,
    relevanceScore: Double = 0.0
) async {
    if #available(iOS 16.2, *) {
        await activity.update(ActivityContent(state: state, staleDate: nil, relevanceScore: relevanceScore))
    } else {
        await activity.update(using: state)
    }
}

@available(iOS 16.1, *)
nonisolated private func endActivityCompat(
    _ activity: Activity<AgentActivityAttributes>,
    state: AgentActivityAttributes.ContentState? = nil,
    dismissalPolicy: ActivityUIDismissalPolicy
) async {
    if #available(iOS 16.2, *) {
        let content = state.map { ActivityContent(state: $0, staleDate: nil) }
        await activity.end(content, dismissalPolicy: dismissalPolicy)
    } else if let state {
        await activity.end(using: state, dismissalPolicy: dismissalPolicy)
    } else {
        await activity.end(dismissalPolicy: dismissalPolicy)
    }
}

@available(iOS 16.1, *)
nonisolated private func endActivityCompat(
    _ activity: Activity<AudioRecordingActivityAttributes>,
    state: AudioRecordingActivityAttributes.ContentState? = nil,
    dismissalPolicy: ActivityUIDismissalPolicy
) async {
    if #available(iOS 16.2, *) {
        let content = state.map { ActivityContent(state: $0, staleDate: nil) }
        await activity.end(content, dismissalPolicy: dismissalPolicy)
    } else if let state {
        await activity.end(using: state, dismissalPolicy: dismissalPolicy)
    } else {
        await activity.end(dismissalPolicy: dismissalPolicy)
    }
}

nonisolated private func encodePushTokenHex(_ data: Data?) -> String? {
    guard let data, !data.isEmpty else { return nil }
    return data.map { String(format: "%02x", $0) }.joined()
}

@available(iOS 16.1, *)
nonisolated private func makeAgentSnapshot(from activity: Activity<AgentActivityAttributes>, state: ActivityState) -> AgentActivitySnapshot {
    AgentActivitySnapshot(
        activityId: activity.id,
        cascadeId: activity.attributes.cascadeId,
        gatewayId: activity.attributes.gatewayId,
        attributesTitle: activity.attributes.conversationTitle,
        contentState: activityContentState(of: activity),
        isActive: state == .active
    )
}

@available(iOS 16.1, *)
nonisolated private func makeRecordingSnapshot(from activity: Activity<AudioRecordingActivityAttributes>, state: ActivityState) -> RecordingActivitySnapshot {
    RecordingActivitySnapshot(
        activityId: activity.id,
        cascadeId: activity.attributes.cascadeId,
        contentState: activityContentState(of: activity),
        isActive: state == .active
    )
}

/// Confines all ActivityKit SDK handles, observers, and XPC calls strictly off `@MainActor`.
/// Commands arrive in deterministic FIFO order via `AsyncStream` (`enqueue(_:)` is non-blocking on MainActor)
/// and execute per-cascade in strict serial order so Swift actor reentrancy can never interleave
/// `start`, `update`, and `end` out of order.
@available(iOS 16.1, *)
private actor ActivityKitBridge {
    private let syncRunner = ActivityKitSyncRunner()
    nonisolated let commandContinuation: AsyncStream<BridgeCommand>.Continuation
    private var pendingStream: AsyncStream<BridgeCommand>?
    private var commandLoopTask: Task<Void, Never>?

    private weak var manager: ActivityManagerCore?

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

    nonisolated func start(manager: ActivityManagerCore) {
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

    private func beginCommandLoop(manager: ActivityManagerCore) {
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
            if isActivityStateAlive(state) {
                let matching = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState), candidate.attributes.cascadeId == cid else { return nil }
                    let snap = makeAgentSnapshot(from: candidate, state: candidateState)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }
                let sorted = matching.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }
                if let winner = sorted.first {
                    return .alive(winner: winner, duplicates: sorted.dropFirst().map(\.box))
                }
                let fallbackSnap = makeAgentSnapshot(from: activity, state: state)
                let fallback = AgentScanRecord(
                    box: box,
                    snapshot: fallbackSnap,
                    tokenHex: encodePushTokenHex(activity.pushToken)
                )
                return .alive(winner: fallback, duplicates: [])
            } else {
                let replacement = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState),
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
                    await endActivityCompat(dupBox.activity, dismissalPolicy: .immediate)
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
                        Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                            let candidateState = candidate.activityState
                            guard isActivityStateAlive(candidateState),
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
            var aliveRecords: [AgentScanRecord] = []
            var aliveAgentIds = Set<String>()
            for activity in allActivities {
                let state = activity.activityState
                guard isActivityStateAlive(state) else { continue }
                aliveAgentIds.insert(activity.id)
                if let targetCascadeId, activity.attributes.cascadeId != targetCascadeId {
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
            var duplicates: [UncheckedActivityBox<AgentActivityAttributes>] = []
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
                await endActivityCompat(dupBox.activity, dismissalPolicy: .immediate)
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
                // Guard against cold-start races (e.g. an existing Push-to-Start Live Activity already exists).
                let existing = Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let state = candidate.activityState
                    guard isActivityStateAlive(state), candidate.attributes.cascadeId == cascadeId else { return nil }
                    let snap = makeAgentSnapshot(from: candidate, state: state)
                    return AgentScanRecord(
                        box: UncheckedActivityBox(activity: candidate),
                        snapshot: snap,
                        tokenHex: encodePushTokenHex(candidate.pushToken)
                    )
                }.sorted { AgentActivitySnapshot.rank($0.snapshot, $1.snapshot) }

                if let winner = existing.first {
                    return .reused(winner: winner, duplicates: existing.dropFirst().map(\.box))
                }

                let activity = try requestActivityCompat(
                    attributes: attributes,
                    state: initialState,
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
                    await endActivityCompat(dupBox.activity, dismissalPolicy: .immediate)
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
            await updateActivityCompat(winner.box.activity, state: initialState)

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
                    await endActivityCompat(box.activity, dismissalPolicy: .immediate)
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
                Activity<AgentActivityAttributes>.activities.compactMap { candidate -> AgentScanRecord? in
                    let candidateState = candidate.activityState
                    guard isActivityStateAlive(candidateState), candidate.attributes.cascadeId == cascadeId else { return nil }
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
        await updateActivityCompat(targetBox.activity, state: state)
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
                let contentState = activityContentState(of: activity)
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
                let contentState = activityContentState(of: activity)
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
            await endActivityCompat(
                target.box.activity,
                state: finalState,
                dismissalPolicy: dismissalPolicy.value
            )
        }
    }

    private func performRefreshDisplayPreferences() async {
        let scan: DisplayPreferenceScanOutcome = await syncRunner.run {
            let agents = Activity<AgentActivityAttributes>.activities.compactMap { activity -> (UncheckedActivityBox<AgentActivityAttributes>, AgentActivityAttributes.ContentState)? in
                guard isActivityStateAlive(activity.activityState) else { return nil }
                let current = activityContentState(of: activity)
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
                let current = activityContentState(of: rec)
                let refreshed = AudioRecordingActivityAttributes.ContentState(
                    recordingStartDate: current.recordingStartDate.addingTimeInterval(0.001),
                    isPaused: current.isPaused,
                    pausedDuration: current.pausedDuration,
                    conversationTitle: current.conversationTitle,
                    cascadeId: current.cascadeId
                )
                return (UncheckedActivityBox(activity: rec), refreshed)
            }

            return DisplayPreferenceScanOutcome(agents: agents, recordings: recordings)
        }

        for (box, refreshed) in scan.agents {
            await updateActivityCompat(box.activity, state: refreshed)
        }
        for (box, refreshed) in scan.recordings {
            await updateActivityCompat(box.activity, state: refreshed)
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
                let activity = try requestActivityCompat(
                    attributes: attributes,
                    state: initialState,
                    pushType: nil,
                    relevanceScore: 100.0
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
                await endActivityCompat(prevBox.activity, dismissalPolicy: .immediate)
            }
            let manager = self.manager
            await MainActor.run {
                manager?.applyAuthorizationState(false)
                manager?.applyRecordingStartFailed(generation: generation)
            }

        case let .created(record, previous):
            for prevBox in previous where prevBox.activity.id != record.snapshot.activityId {
                await endActivityCompat(prevBox.activity, dismissalPolicy: .immediate)
            }

            if latestRecordingGen != generation {
                // Recording was stopped or restarted while Activity.request was in flight.
                await endActivityCompat(record.box.activity, dismissalPolicy: .immediate)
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
        await updateActivityCompat(targetBox.activity, state: state, relevanceScore: 100.0)
    }

    private func performEndAllRecordings() async {
        recordingHandle = nil
        let activeBoxes: [UncheckedActivityBox<AudioRecordingActivityAttributes>] = await syncRunner.run {
            Activity<AudioRecordingActivityAttributes>.activities.compactMap { act -> UncheckedActivityBox<AudioRecordingActivityAttributes>? in
                act.activityState == .active ? UncheckedActivityBox(activity: act) : nil
            }
        }
        for box in activeBoxes {
            await endActivityCompat(box.activity, dismissalPolicy: .immediate)
        }
    }
}

// MARK: - MainActor ActivityManagerCore (iOS 16.1+ Implementation)

@available(iOS 16.1, *)
@MainActor
private final class ActivityManagerCore {
    private let bridge = ActivityKitBridge()

    /// Pure value-type snapshots mirrored from `ActivityKitBridge`.
    /// `@MainActor` never calls ActivityKit APIs and never retains/releases `Activity<T>` instances.
    private var activeSnapshotsByCascade: [String: AgentActivitySnapshot] = [:]
    private var recordingSnapshot: RecordingActivitySnapshot?

    /// Three-state authorization cache (`nil` = loading on cold start, `true` = enabled, `false` = disabled).
    /// Prevents `syncWithConversations` from terminating live Push-to-Start activities before initial probe finishes.
    private var cachedAuthorizationEnabled: Bool?
    private var hasCompletedInitialHydration = false
    private var initialHydrationWaiters: [CheckedContinuation<Void, Never>] = []

    private var observersStarted = false
    private var reconcileInFlight = false
    private var reconcilePendingForce = false
    private var reconcilePendingReportTokens = false
    private var lastReconcileCompletedAt: Date?
    private var lastTokenReportReconcileCompletedAt: Date?
    private var didCleanupWhileDisabled = false

    private var startingCascadeIds: Set<String> = []
    private var cascadeGenerationByCascade: [String: UInt64] = [:]
    private var cascadeUpdateSeqByCascade: [String: UInt64] = [:]
    private var globalEndAllGeneration: UInt64 = 0

    private var isStartingRecordingActivity = false
    private var recordingGeneration: UInt64 = 0
    private var recordingUpdateSeq: UInt64 = 0

    private var activityStartDates: [String: Date] = [:]
    private var locallyDismissedCascadeIds: Set<String> = []

    /// Semantic snapshot + trailing-edge throttle state per cascadeId so streaming frames
    /// (3-4/sec) do not flood ActivityKit / SpringBoard XPC while idle or mid-step.
    private struct LiveActivityUpdateSignature: Equatable {
        let title: String
        let status: String
        let stepCount: Int
        let latestAction: String
        let runningTaskCount: Int
        let activeTaskTitle: String?
        let hasPendingAction: Bool
        let pendingStepIndex: Int?
        let pendingActionKind: String?

        func isCriticalTransition(from previous: LiveActivityUpdateSignature?) -> Bool {
            guard let previous else { return true }
            return status != previous.status
                || hasPendingAction != previous.hasPendingAction
                || pendingStepIndex != previous.pendingStepIndex
                || pendingActionKind != previous.pendingActionKind
                || runningTaskCount != previous.runningTaskCount
                || title != previous.title
        }
    }

    private static let routineUpdateMinInterval: TimeInterval = 3.0
    private static let reconcileCoalesceInterval: TimeInterval = 0.5
    private var lastPushedSignatureByCascade: [String: LiveActivityUpdateSignature] = [:]
    private var lastPushDateByCascade: [String: Date] = [:]
    private var pendingThrottledUpdateTasks: [String: Task<Void, Never>] = [:]
    private var pendingThrottledStates: [String: (signature: LiveActivityUpdateSignature, state: AgentActivityAttributes.ContentState)] = [:]
    private static let dismissedProceedStepsKey = "mgy.dismissedProceedSteps.v1"
    private var dismissedProceedSteps: [String: Int] = {
        (UserDefaults.standard.dictionary(forKey: "mgy.dismissedProceedSteps.v1") as? [String: Int]) ?? [:]
    }()

    public func markProceedDismissed(cascadeId: String, stepCount: Int) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        dismissedProceedSteps[cid] = max(0, stepCount)
        locallyDismissedCascadeIds.insert(cid)
        UserDefaults.standard.set(dismissedProceedSteps, forKey: Self.dismissedProceedStepsKey)
    }

    public func clearProceedDismissed(cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        if dismissedProceedSteps.removeValue(forKey: cid) != nil {
            UserDefaults.standard.set(dismissedProceedSteps, forKey: Self.dismissedProceedStepsKey)
        }
        locallyDismissedCascadeIds.remove(cid)
    }

    public func isProceedDismissed(cascadeId: String, stepCount: Int) -> Bool {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let dismissedAt = dismissedProceedSteps[cid] else { return false }
        if dismissedAt <= 0 { return true }
        return stepCount <= dismissedAt
    }

    private static let optimisticStartGraceSeconds: TimeInterval = 8.0
    /// Max concurrent session cards (needs-action first, then most recently active).
    static let maxConcurrentCards = 3

    private static func pendingActivityId(for cascadeId: String) -> String {
        "pending:\(cascadeId)"
    }

    public init() {
        bridge.start(manager: self)
        bridge.enqueue(.startAuthObserver)
        scheduleFullReconcile(reportTokens: false, force: true)
    }

    deinit {
        bridge.shutdown()
    }

    private func nextCascadeGeneration(for cascadeId: String) -> UInt64 {
        let next = (cascadeGenerationByCascade[cascadeId] ?? 0) &+ 1
        cascadeGenerationByCascade[cascadeId] = next
        return next
    }

    private func nextCascadeUpdateSeq(for cascadeId: String) -> UInt64 {
        let next = (cascadeUpdateSeqByCascade[cascadeId] ?? 0) &+ 1
        cascadeUpdateSeqByCascade[cascadeId] = next
        return next
    }

    private func nextRecordingGeneration() -> UInt64 {
        recordingGeneration &+= 1
        return recordingGeneration
    }

    private func nextRecordingUpdateSeq() -> UInt64 {
        recordingUpdateSeq &+= 1
        return recordingUpdateSeq
    }

    /// Starts observing ActivityKit push-to-start tokens and active Live Activity update tokens
    /// so the local gateway can remotely launch, update, and end Dynamic Island sessions via APNs.
    public func startRemoteTokenObservers() {
        guard !observersStarted else { return }
        observersStarted = true
        bridge.enqueue(.startRemoteObservers)

        // Reconcile existing alive activities (reporting push tokens to the gateway) and
        // re-publish once so pre-upgrade or Push-to-Start cards immediately adopt the latest
        // lock-screen renderer and synced App Group theme/privacy preferences.
        reconcileActiveActivities()
        refreshActiveActivitiesForDisplayPreference()
    }

    /// Reconciles active Live Activities on launch or foreground resume off `@MainActor`:
    /// ensures 1 activity per cascade and fresh token observers.
    public func reconcileActiveActivities() {
        scheduleFullReconcile(reportTokens: true, force: false)
    }

    /// Awaits initial off-MainActor ActivityKit hydration (for cold-started `LiveActivityIntent`s
    /// running in the background host process before `ConversationListView` has appeared).
    public func ensureHydrated() async {
        if hasCompletedInitialHydration { return }
        if !reconcileInFlight {
            scheduleFullReconcile(reportTokens: false, force: true)
        }
        await withCheckedContinuation { continuation in
            if hasCompletedInitialHydration {
                continuation.resume()
            } else {
                initialHydrationWaiters.append(continuation)
            }
        }
    }

    /// Waits for queued off-MainActor updates/ends for `cascadeId` to complete before a background
    /// `LiveActivityIntent.perform()` returns `.result()` and iOS suspends the host process.
    public func flushPendingOperations(for cascadeId: String) async {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        if let pendingTask = pendingThrottledUpdateTasks.removeValue(forKey: cid) {
            pendingTask.cancel()
            if let pending = pendingThrottledStates.removeValue(forKey: cid),
               hasActiveActivity(for: cid),
               lastPushedSignatureByCascade[cid] != pending.signature {
                lastPushedSignatureByCascade[cid] = pending.signature
                lastPushDateByCascade[cid] = Date()
                dispatchUpdateToBridge(cascadeId: cid, state: pending.state)
            }
        }
        await withCheckedContinuation { continuation in
            bridge.enqueue(.flushCascade(cascadeId: cid, completion: continuation))
        }
    }

    private func scheduleFullReconcile(reportTokens: Bool, force: Bool) {
        if reconcileInFlight {
            if reportTokens { reconcilePendingReportTokens = true }
            if force { reconcilePendingForce = true }
            return
        }
        if !force {
            let lastAt = reportTokens ? lastTokenReportReconcileCompletedAt : lastReconcileCompletedAt
            if let lastAt, Date().timeIntervalSince(lastAt) < Self.reconcileCoalesceInterval {
                return
            }
        }
        reconcileInFlight = true
        let startGlobalGen = globalEndAllGeneration
        let startCascadeGens = cascadeGenerationByCascade
        let startRecGen = recordingGeneration
        bridge.enqueue(
            .reconcile(
                targetCascadeId: nil,
                reportTokens: reportTokens,
                startGlobalEndAllGen: startGlobalGen,
                startCascadeGens: startCascadeGens,
                startRecordingGen: startRecGen,
                completion: nil
            )
        )
    }

    // MARK: - Bridge -> MainActor Callbacks

    fileprivate func applyAuthorizationState(_ enabled: Bool) {
        let previous = cachedAuthorizationEnabled
        cachedAuthorizationEnabled = enabled
        if enabled {
            didCleanupWhileDisabled = false
        } else if previous != false {
            endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
            endRecordingActivity()
            didCleanupWhileDisabled = true
        }
    }

    fileprivate func applyReconcileResult(
        _ result: ReconcileSnapshotResult,
        reportTokens: Bool,
        startGlobalEndAllGen: UInt64,
        startCascadeGens: [String: UInt64],
        startRecordingGen: UInt64
    ) {
        let previousAuth = cachedAuthorizationEnabled
        cachedAuthorizationEnabled = result.isAuthorized
        if result.isAuthorized {
            didCleanupWhileDisabled = false
        }

        let shouldReportTokens = reportTokens || reconcilePendingReportTokens

        if globalEndAllGeneration == startGlobalEndAllGen {
            if result.targetCascadeId == nil {
                let winnerCids = Set(result.winnersByCascade.keys)
                for cid in Array(activeSnapshotsByCascade.keys) where !winnerCids.contains(cid) {
                    guard !startingCascadeIds.contains(cid),
                          cascadeGenerationByCascade[cid] == startCascadeGens[cid] else { continue }
                    activeSnapshotsByCascade.removeValue(forKey: cid)
                    activityStartDates.removeValue(forKey: cid)
                }
            }

            for (cid, entry) in result.winnersByCascade {
                guard cascadeGenerationByCascade[cid] == startCascadeGens[cid] else { continue }
                activeSnapshotsByCascade[cid] = entry.snapshot
                if activityStartDates[cid] == nil, let startedAt = entry.snapshot.contentState.startedAt {
                    activityStartDates[cid] = startedAt
                }
                if shouldReportTokens, let hex = entry.tokenHex {
                    PushNotificationManager.shared.updateLiveActivityToken(
                        cascadeId: cid,
                        tokenHex: hex,
                        gatewayId: entry.snapshot.gatewayId
                    )
                }
            }
        }

        if result.targetCascadeId == nil,
           recordingGeneration == startRecordingGen,
           !isStartingRecordingActivity {
            recordingSnapshot = result.recordingSnapshot
        }

        if result.targetCascadeId == nil {
            reconcileInFlight = false
            let completedAt = Date()
            lastReconcileCompletedAt = completedAt
            if shouldReportTokens {
                lastTokenReportReconcileCompletedAt = completedAt
            }

            if !hasCompletedInitialHydration {
                hasCompletedInitialHydration = true
                let waiters = initialHydrationWaiters
                initialHydrationWaiters.removeAll()
                for waiter in waiters {
                    waiter.resume()
                }
            }

            let rerunForce = reconcilePendingForce
            let rerunReportTokens = reconcilePendingReportTokens && !shouldReportTokens
            reconcilePendingForce = false
            reconcilePendingReportTokens = false
            if rerunForce || rerunReportTokens {
                scheduleFullReconcile(reportTokens: rerunReportTokens || observersStarted, force: rerunForce)
            }
        }

        if !result.isAuthorized && previousAuth != false {
            endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
            endRecordingActivity()
            didCleanupWhileDisabled = true
        }
    }

    fileprivate func applySystemActivityAlive(snapshot: AgentActivitySnapshot, tokenHex: String?) {
        let cid = snapshot.cascadeId
        locallyDismissedCascadeIds.remove(cid)
        didCleanupWhileDisabled = false
        if let existing = activeSnapshotsByCascade[cid],
           existing.activityId == snapshot.activityId,
           existing.contentState.lastUpdated > snapshot.contentState.lastUpdated {
            // Preserve newer optimistic state already enqueued by MainActor.
            activeSnapshotsByCascade[cid] = snapshot.updatingContentState(existing.contentState)
        } else {
            activeSnapshotsByCascade[cid] = snapshot
        }
        if activityStartDates[cid] == nil, let startedAt = snapshot.contentState.startedAt {
            activityStartDates[cid] = startedAt
        }
        if let hex = tokenHex {
            PushNotificationManager.shared.updateLiveActivityToken(
                cascadeId: cid,
                tokenHex: hex,
                gatewayId: snapshot.gatewayId
            )
        }
    }

    fileprivate func applyLiveActivityToken(
        activityId: String,
        cascadeId: String,
        gatewayId: String?,
        tokenHex: String
    ) {
        guard let current = activeSnapshotsByCascade[cascadeId] else { return }
        let matchesId = current.activityId == activityId
            || (startingCascadeIds.contains(cascadeId) && current.activityId == Self.pendingActivityId(for: cascadeId))
        guard matchesId else { return }
        PushNotificationManager.shared.updateLiveActivityToken(
            cascadeId: cascadeId,
            tokenHex: tokenHex,
            gatewayId: gatewayId
        )
    }

    fileprivate func applyStartSucceeded(
        cascadeId: String,
        generation: UInt64,
        globalGen: UInt64,
        snapshot: AgentActivitySnapshot,
        tokenHex: String?
    ) {
        if cascadeGenerationByCascade[cascadeId] == generation {
            startingCascadeIds.remove(cascadeId)
        }
        guard cascadeGenerationByCascade[cascadeId] == generation,
              globalEndAllGeneration == globalGen else { return }

        if let optimistic = activeSnapshotsByCascade[cascadeId],
           optimistic.contentState.lastUpdated > snapshot.contentState.lastUpdated {
            activeSnapshotsByCascade[cascadeId] = snapshot.updatingContentState(optimistic.contentState)
        } else {
            activeSnapshotsByCascade[cascadeId] = snapshot
        }

        if let hex = tokenHex {
            PushNotificationManager.shared.updateLiveActivityToken(
                cascadeId: cascadeId,
                tokenHex: hex,
                gatewayId: snapshot.gatewayId
            )
        }
    }

    fileprivate func applyStartFailed(cascadeId: String, generation: UInt64, globalGen: UInt64) {
        if cascadeGenerationByCascade[cascadeId] == generation {
            startingCascadeIds.remove(cascadeId)
        }
        guard cascadeGenerationByCascade[cascadeId] == generation,
              globalEndAllGeneration == globalGen else { return }
        activeSnapshotsByCascade.removeValue(forKey: cascadeId)
        activityStartDates.removeValue(forKey: cascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: cascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: cascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: cascadeId)
        lastPushDateByCascade.removeValue(forKey: cascadeId)
    }

    fileprivate func applyStartCancelled(cascadeId: String, generation: UInt64) {
        if cascadeGenerationByCascade[cascadeId] == generation {
            startingCascadeIds.remove(cascadeId)
        }
    }

    fileprivate func applyActivityEnded(
        cascadeId: String,
        endedActivityId: String,
        wasDismissed: Bool,
        replacement: AgentActivityEntry?
    ) {
        guard !startingCascadeIds.contains(cascadeId) else { return }
        guard activeSnapshotsByCascade[cascadeId]?.activityId == endedActivityId else { return }

        if let rep = replacement {
            activeSnapshotsByCascade[cascadeId] = rep.snapshot
            if let hex = rep.tokenHex {
                PushNotificationManager.shared.updateLiveActivityToken(
                    cascadeId: cascadeId,
                    tokenHex: hex,
                    gatewayId: rep.snapshot.gatewayId
                )
            }
            return
        }

        activeSnapshotsByCascade.removeValue(forKey: cascadeId)
        activityStartDates.removeValue(forKey: cascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: cascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: cascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: cascadeId)
        lastPushDateByCascade.removeValue(forKey: cascadeId)
        PushNotificationManager.shared.dropCachedLiveActivityToken(cascadeId: cascadeId)
        if wasDismissed {
            locallyDismissedCascadeIds.insert(cascadeId)
        }
    }

    fileprivate func applyRecordingStartSucceeded(generation: UInt64, snapshot: RecordingActivitySnapshot) {
        guard recordingGeneration == generation else { return }
        isStartingRecordingActivity = false
        if let optimistic = recordingSnapshot,
           optimistic.activityId == Self.pendingActivityId(for: "recording"),
           optimistic.contentState != snapshot.contentState {
            recordingSnapshot = snapshot.updatingContentState(optimistic.contentState)
        } else {
            recordingSnapshot = snapshot
        }
    }

    fileprivate func applyRecordingStartFailed(generation: UInt64) {
        guard recordingGeneration == generation else { return }
        isStartingRecordingActivity = false
        recordingSnapshot = nil
    }

    fileprivate func applyRecordingStartCancelled(generation: UInt64) {
        if recordingGeneration == generation {
            isStartingRecordingActivity = false
        }
    }

    // MARK: - Pure In-Memory Queries (Zero ActivityKit Calls on @MainActor)

    public var isLiveActivityEnabled: Bool {
        cachedAuthorizationEnabled ?? true
    }

    private var currentSnapshot: AgentActivitySnapshot? {
        activeSnapshotsByCascade.values.sorted(by: AgentActivitySnapshot.rank).first
    }

    public var currentCascadeId: String? {
        currentSnapshot?.cascadeId
    }

    public var hasActiveActivity: Bool {
        currentSnapshot != nil
    }

    public func hasActiveActivity(for cascadeId: String) -> Bool {
        guard !cascadeId.isEmpty else { return false }
        return activeSnapshotsByCascade[cascadeId] != nil || startingCascadeIds.contains(cascadeId)
    }

    /// Triggers an asynchronous off-MainActor deduplication sweep.
    public func deduplicateActivities(for targetCascadeId: String? = nil) {
        if let cid = targetCascadeId, !cid.isEmpty {
            let startGlobalGen = globalEndAllGeneration
            let startCascadeGens = cascadeGenerationByCascade
            let startRecGen = recordingGeneration
            bridge.enqueue(
                .reconcile(
                    targetCascadeId: cid,
                    reportTokens: observersStarted,
                    startGlobalEndAllGen: startGlobalGen,
                    startCascadeGens: startCascadeGens,
                    startRecordingGen: startRecGen,
                    completion: nil
                )
            )
        } else {
            scheduleFullReconcile(reportTokens: observersStarted, force: false)
        }
    }

    // MARK: - Lifecycle Mutations (Optimistic MainActor Snapshot + Async Off-MainActor Bridge)

    public func startActivity(
        title: String,
        cascadeId: String,
        status: String = "RUNNING",
        stepCount: Int = 1,
        latestAction: String = String(localized: "开始执行任务..."),
        runningTaskCount: Int = 0,
        runningTasks: [AgentTaskSnapshot] = [],
        activeTaskTitle: String? = nil,
        activeTaskCommand: String? = nil,
        hasPendingAction: Bool = false,
        pendingStepIndex: Int? = nil,
        pendingActionKind: String? = nil
    ) {
        guard isLiveActivityEnabled,
              !cascadeId.isEmpty,
              !cascadeId.hasPrefix("local_draft_"),
              !cascadeId.hasPrefix("draft_") else { return }

        locallyDismissedCascadeIds.remove(cascadeId)
        didCleanupWhileDisabled = false

        // 1. If an alive (or starting) activity already exists for this conversation, update in-place to avoid duplicates.
        if hasActiveActivity(for: cascadeId) {
            updateActivity(
                cascadeId: cascadeId,
                title: title,
                status: status,
                stepCount: stepCount,
                latestAction: latestAction,
                runningTaskCount: runningTaskCount,
                runningTasks: runningTasks,
                activeTaskTitle: activeTaskTitle,
                activeTaskCommand: activeTaskCommand,
                hasPendingAction: hasPendingAction,
                pendingStepIndex: pendingStepIndex,
                pendingActionKind: pendingActionKind
            )
            return
        }

        // Cap concurrent cards: needs-action sessions outrank routine ones.
        if activeSnapshotsByCascade.count >= Self.maxConcurrentCards {
            guard hasPendingAction else { return }
            let victim = activeSnapshotsByCascade
                .filter { !$0.value.contentState.hasPendingAction }
                .min { (activityStartDates[$0.key] ?? .distantPast) < (activityStartDates[$1.key] ?? .distantPast) }?.key
            guard let victim else { return }
            endActivity(for: victim, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
        }

        // Guard against re-entrant duplicate requests for the same cascade.
        guard !startingCascadeIds.contains(cascadeId) else { return }
        startingCascadeIds.insert(cascadeId)

        let resolvedTitle = title.trimmingCharacters(in: .whitespacesAndNewlines)
        let safeTitle = resolvedTitle.isEmpty ? "Multigravity Agent" : resolvedTitle
        let activeProf = GatewayProfileStore.shared.activeProfile
        let activeGwId = activeProf?.gatewayId ?? activeProf?.id
        let activeGwLabel = GatewayProfileStore.shared.hasMultipleGateways ? activeProf?.resolvedDisplayName : nil
        let attributes = AgentActivityAttributes(
            conversationTitle: safeTitle,
            cascadeId: cascadeId,
            gatewayId: activeGwId,
            gatewayLabel: activeGwLabel
        )
        let now = Date()
        let resolvedAction = latestAction.isEmpty
            ? (runningTaskCount > 0 ? String(localized: "正在执行后台任务...") : String(localized: "正在执行..."))
            : latestAction
        let initialContentState = AgentActivityAttributes.ContentState(
            conversationTitle: safeTitle,
            status: status,
            stepCount: max(1, stepCount),
            latestAction: resolvedAction,
            runningTaskCount: runningTaskCount,
            runningTasks: runningTasks,
            activeTaskTitle: activeTaskTitle,
            activeTaskCommand: activeTaskCommand,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: hasPendingAction ? pendingStepIndex : nil,
            pendingActionKind: hasPendingAction ? pendingActionKind : nil,
            startedAt: now,
            lastUpdated: now
        )

        let generation = nextCascadeGeneration(for: cascadeId)
        let globalGen = globalEndAllGeneration
        let optimisticSnapshot = AgentActivitySnapshot(
            activityId: Self.pendingActivityId(for: cascadeId),
            cascadeId: cascadeId,
            gatewayId: activeGwId,
            attributesTitle: safeTitle,
            contentState: initialContentState,
            isActive: true
        )
        activeSnapshotsByCascade[cascadeId] = optimisticSnapshot
        activityStartDates[cascadeId] = now
        lastPushedSignatureByCascade[cascadeId] = LiveActivityUpdateSignature(
            title: safeTitle,
            status: status,
            stepCount: max(1, stepCount),
            latestAction: resolvedAction,
            runningTaskCount: runningTaskCount,
            activeTaskTitle: activeTaskTitle,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: hasPendingAction ? pendingStepIndex : nil,
            pendingActionKind: hasPendingAction ? pendingActionKind : nil
        )
        lastPushDateByCascade[cascadeId] = now

        bridge.enqueue(
            .startAgent(
                cascadeId: cascadeId,
                generation: generation,
                globalGen: globalGen,
                attributes: attributes,
                initialState: initialContentState
            )
        )
    }

    public func updateActivity(
        cascadeId: String? = nil,
        title: String? = nil,
        status: String,
        stepCount: Int,
        latestAction: String,
        runningTaskCount: Int = 0,
        runningTasks: [AgentTaskSnapshot] = [],
        activeTaskTitle: String? = nil,
        activeTaskCommand: String? = nil,
        hasPendingAction: Bool = false,
        pendingStepIndex: Int? = nil,
        pendingActionKind: String? = nil
    ) {
        let snapshot: AgentActivitySnapshot?
        if let cid = cascadeId, !cid.isEmpty {
            snapshot = activeSnapshotsByCascade[cid]
        } else {
            snapshot = currentSnapshot
        }
        guard let snapshot else { return }

        let actionText: String
        if !latestAction.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            actionText = latestAction
        } else if runningTaskCount > 0 {
            actionText = String(localized: "正在执行后台任务...")
        } else if stepCount > 0 {
            actionText = String(localized: "正在执行第 \(stepCount) 步...", locale: AppUILanguage.westernDigitLocale)
        } else {
            actionText = String(localized: "正在执行...")
        }

        let resolvedTitle: String
        if let newTitle = title?.trimmingCharacters(in: .whitespacesAndNewlines), !newTitle.isEmpty {
            resolvedTitle = newTitle
        } else if !snapshot.contentState.conversationTitle.isEmpty {
            resolvedTitle = snapshot.contentState.conversationTitle
        } else {
            resolvedTitle = snapshot.attributesTitle
        }

        let cidKey = snapshot.cascadeId
        let signature = LiveActivityUpdateSignature(
            title: resolvedTitle,
            status: status,
            stepCount: stepCount,
            latestAction: actionText,
            runningTaskCount: runningTaskCount,
            activeTaskTitle: activeTaskTitle,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: hasPendingAction ? pendingStepIndex : nil,
            pendingActionKind: hasPendingAction ? pendingActionKind : nil
        )

        let previousSig = lastPushedSignatureByCascade[cidKey]
        if previousSig == signature && pendingThrottledStates[cidKey] == nil {
            // Identical semantic state: skip redundant XPC push completely.
            return
        }

        let now = Date()
        let preservedStartedAt = snapshot.contentState.startedAt ?? activityStartDates[cidKey] ?? now
        if activityStartDates[cidKey] == nil {
            activityStartDates[cidKey] = preservedStartedAt
        }
        let updatedState = AgentActivityAttributes.ContentState(
            conversationTitle: resolvedTitle,
            status: status,
            stepCount: stepCount,
            latestAction: actionText,
            runningTaskCount: runningTaskCount,
            runningTasks: runningTasks,
            activeTaskTitle: activeTaskTitle,
            activeTaskCommand: activeTaskCommand,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: hasPendingAction ? pendingStepIndex : nil,
            pendingActionKind: hasPendingAction ? pendingActionKind : nil,
            startedAt: preservedStartedAt,
            lastUpdated: now
        )

        // Mirror latest state in memory so subsequent reads (e.g. updateTitle / syncWithConversations) never stale-read.
        activeSnapshotsByCascade[cidKey] = snapshot.updatingContentState(updatedState)

        let isCritical = signature.isCriticalTransition(from: previousSig)
        let elapsedSinceLastPush = lastPushDateByCascade[cidKey].map { now.timeIntervalSince($0) } ?? .greatestFiniteMagnitude

        if isCritical || elapsedSinceLastPush >= Self.routineUpdateMinInterval {
            pendingThrottledUpdateTasks[cidKey]?.cancel()
            pendingThrottledUpdateTasks.removeValue(forKey: cidKey)
            pendingThrottledStates.removeValue(forKey: cidKey)
            lastPushedSignatureByCascade[cidKey] = signature
            lastPushDateByCascade[cidKey] = now
            dispatchUpdateToBridge(cascadeId: cidKey, state: updatedState)
        } else {
            // Coalesce routine step/action progress updates on a 3.0s trailing edge.
            pendingThrottledStates[cidKey] = (signature: signature, state: updatedState)
            if pendingThrottledUpdateTasks[cidKey] == nil {
                let delay = max(0.25, Self.routineUpdateMinInterval - elapsedSinceLastPush)
                pendingThrottledUpdateTasks[cidKey] = Task { @MainActor [weak self] in
                    try? await Task.sleep(nanoseconds: UInt64(delay * 1_000_000_000))
                    guard let self, !Task.isCancelled else { return }
                    self.pendingThrottledUpdateTasks.removeValue(forKey: cidKey)
                    guard let pending = self.pendingThrottledStates.removeValue(forKey: cidKey),
                          self.hasActiveActivity(for: cidKey) else { return }
                    if self.lastPushedSignatureByCascade[cidKey] == pending.signature {
                        return
                    }
                    self.lastPushedSignatureByCascade[cidKey] = pending.signature
                    self.lastPushDateByCascade[cidKey] = Date()
                    self.dispatchUpdateToBridge(cascadeId: cidKey, state: pending.state)
                }
            }
        }
    }

    private func dispatchUpdateToBridge(cascadeId: String, state: AgentActivityAttributes.ContentState) {
        let generation = cascadeGenerationByCascade[cascadeId] ?? 0
        let updateSeq = nextCascadeUpdateSeq(for: cascadeId)
        bridge.enqueue(
            .updateAgent(
                cascadeId: cascadeId,
                generation: generation,
                updateSeq: updateSeq,
                state: state
            )
        )
    }

    public func updateTitle(cascadeId: String, newTitle: String) {
        guard let snapshot = activeSnapshotsByCascade[cascadeId] else { return }
        let state = snapshot.contentState
        updateActivity(
            cascadeId: cascadeId,
            title: newTitle,
            status: state.status,
            stepCount: state.stepCount,
            latestAction: state.latestAction,
            runningTaskCount: state.runningTaskCount,
            runningTasks: state.runningTasks,
            activeTaskTitle: state.activeTaskTitle,
            activeTaskCommand: state.activeTaskCommand,
            hasPendingAction: state.hasPendingAction,
            pendingStepIndex: state.pendingStepIndex,
            pendingActionKind: state.pendingActionKind
        )
    }

    /// Re-publishes the current ContentState for all alive Live Activities off `@MainActor` so SpringBoard
    /// immediately re-evaluates SwiftUI views after local display preferences (e.g. summary visibility) change.
    public func refreshActiveActivitiesForDisplayPreference() {
        bridge.enqueue(.refreshDisplayPreferences)
    }

    private static func localizedEndSummary(for finalStatus: String) -> String {
        switch finalStatus {
        case "COMPLETED":
            return String(localized: "任务已完成")
        case "CANCELLED":
            return String(localized: "任务已终止")
        case "FAILED":
            return String(localized: "执行遇到错误")
        default:
            return String(localized: "执行已结束")
        }
    }

    public func endActivity(
        for cascadeId: String? = nil,
        finalStatus: String = "COMPLETED",
        dismissalPolicy: ActivityDismissalPolicy = .after(Date().addingTimeInterval(4)),
        suppressAutoRestart: Bool = false
    ) {
        guard let targetCascadeId = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
              !targetCascadeId.isEmpty else {
            endAllActivities(finalStatus: finalStatus, dismissalPolicy: dismissalPolicy)
            return
        }

        let generation = nextCascadeGeneration(for: targetCascadeId)
        startingCascadeIds.remove(targetCascadeId)
        activeSnapshotsByCascade.removeValue(forKey: targetCascadeId)
        activityStartDates.removeValue(forKey: targetCascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: targetCascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: targetCascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: targetCascadeId)
        lastPushDateByCascade.removeValue(forKey: targetCascadeId)
        if suppressAutoRestart {
            locallyDismissedCascadeIds.insert(targetCascadeId)
        } else {
            locallyDismissedCascadeIds.remove(targetCascadeId)
        }
        PushNotificationManager.shared.clearLiveActivityToken(cascadeId: targetCascadeId)

        let summary = Self.localizedEndSummary(for: finalStatus)
        bridge.enqueue(
            .endAgent(
                cascadeId: targetCascadeId,
                generation: generation,
                finalStatus: finalStatus,
                summary: summary,
                dismissalPolicy: SendableDismissalPolicy(value: dismissalPolicy.kitPolicy)
            )
        )
    }

    public func endAllActivities(
        finalStatus: String = "CANCELLED",
        dismissalPolicy: ActivityDismissalPolicy = .immediate
    ) {
        globalEndAllGeneration &+= 1
        let globalGen = globalEndAllGeneration
        let cids = Set(activeSnapshotsByCascade.keys).union(startingCascadeIds)
        for cid in cids {
            _ = nextCascadeGeneration(for: cid)
        }
        startingCascadeIds.removeAll()
        activeSnapshotsByCascade.removeAll()
        activityStartDates.removeAll()
        locallyDismissedCascadeIds.removeAll()
        for (_, t) in pendingThrottledUpdateTasks { t.cancel() }
        pendingThrottledUpdateTasks.removeAll()
        pendingThrottledStates.removeAll()
        lastPushedSignatureByCascade.removeAll()
        lastPushDateByCascade.removeAll()
        for cid in cids {
            PushNotificationManager.shared.clearLiveActivityToken(cascadeId: cid)
        }

        let summary = Self.localizedEndSummary(for: finalStatus)
        bridge.enqueue(
            .endAllAgents(
                globalGen: globalGen,
                finalStatus: finalStatus,
                summary: summary,
                dismissalPolicy: SendableDismissalPolicy(value: dismissalPolicy.kitPolicy)
            )
        )
    }

    /// Reconciles Live Activities with the authoritative server conversation list strictly using
    /// `@MainActor` in-memory snapshots (zero synchronous ActivityKit SDK calls on Thread 0).
    public func syncWithConversations(_ conversations: [ConversationItem]) {
        guard AppSettings.shared.enableLiveActivities, cachedAuthorizationEnabled != false else {
            if !didCleanupWhileDisabled || !activeSnapshotsByCascade.isEmpty || !startingCascadeIds.isEmpty {
                didCleanupWhileDisabled = true
                endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
            }
            return
        }
        didCleanupWhileDisabled = false

        let convById = Dictionary(conversations.map { ($0.id, $0) }, uniquingKeysWith: { _, new in new })
        let now = Date()

        let activeProf = GatewayProfileStore.shared.activeProfile
        let activeGwIds: Set<String> = {
            var ids = Set<String>()
            if let gid = activeProf?.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines), !gid.isEmpty {
                ids.insert(gid)
            }
            if let pid = activeProf?.id.trimmingCharacters(in: .whitespacesAndNewlines), !pid.isEmpty {
                ids.insert(pid)
            }
            return ids
        }()

        // 1. Reconcile existing alive snapshots against server state
        let aliveSnapshot = Array(activeSnapshotsByCascade)
        for (cid, snapshot) in aliveSnapshot {
            let actGwId = snapshot.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !actGwId.isEmpty && !activeGwIds.isEmpty && !activeGwIds.contains(actGwId) {
                continue
            }
            if let item = convById[cid] {
                if item.isArchived {
                    endActivity(for: cid, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
                    continue
                }
                let isProceedSuppressed = !item.isWorking && item.status.needsAction && isProceedDismissed(cascadeId: cid, stepCount: item.stepCount)
                let isWorking = item.isWorking || (item.status.needsAction && !isProceedSuppressed)
                if !isWorking {
                    if !isProceedSuppressed {
                        locallyDismissedCascadeIds.remove(cid)
                    }
                    if let startedAt = activityStartDates[cid],
                       now.timeIntervalSince(startedAt) < Self.optimisticStartGraceSeconds {
                        continue
                    }
                    let finalStatus = item.status.isError ? "FAILED" : "COMPLETED"
                    endActivity(
                        for: cid,
                        finalStatus: finalStatus,
                        dismissalPolicy: isProceedSuppressed ? .immediate : .after(Date().addingTimeInterval(4)),
                        suppressAutoRestart: isProceedSuppressed
                    )
                } else {
                    let currentTitle = snapshot.contentState.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
                    let incomingTitle = item.title.trimmingCharacters(in: .whitespacesAndNewlines)
                    if (currentTitle.isEmpty || currentTitle == "未命名会话" || currentTitle == "Multigravity Agent"),
                       !incomingTitle.isEmpty, incomingTitle != "未命名会话" {
                        updateTitle(cascadeId: cid, newTitle: incomingTitle)
                    }
                }
            } else if !conversations.isEmpty {
                if let startedAt = activityStartDates[cid],
                   now.timeIntervalSince(startedAt) < Self.optimisticStartGraceSeconds {
                    continue
                }
                endActivity(for: cid, finalStatus: "COMPLETED")
            }
        }

        // 2. Rank working sessions (needs-action first, then most recent) and keep only the top N cards
        var working: [ConversationItem] = []
        for item in conversations {
            guard !item.isSubagent, !item.isDraft, !item.isArchived else { continue }
            let isProceedSuppressed = !item.isWorking && item.status.needsAction && isProceedDismissed(cascadeId: item.id, stepCount: item.stepCount)
            let isWorking = item.isWorking || (item.status.needsAction && !isProceedSuppressed)
            if !isWorking {
                if !isProceedSuppressed {
                    locallyDismissedCascadeIds.remove(item.id)
                }
                continue
            }
            working.append(item)
        }
        working.sort {
            if $0.status.needsAction != $1.status.needsAction { return $0.status.needsAction }
            return ($0.lastModified ?? .distantPast) > ($1.lastModified ?? .distantPast)
        }
        let allowed = Set(working.prefix(Self.maxConcurrentCards).map { $0.id })
        if !conversations.isEmpty {
            for cid in Array(activeSnapshotsByCascade.keys) where !allowed.contains(cid) {
                if let snapshot = activeSnapshotsByCascade[cid] {
                    let actGwId = snapshot.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    if !actGwId.isEmpty && !activeGwIds.isEmpty && !activeGwIds.contains(actGwId) {
                        continue
                    }
                }
                if let item = convById[cid], !(item.isWorking || item.status.needsAction) {
                    continue // finished sessions are handled above
                }
                if let startedAt = activityStartDates[cid],
                   now.timeIntervalSince(startedAt) < Self.optimisticStartGraceSeconds, convById[cid] == nil {
                    continue
                }
                endActivity(for: cid, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
            }
        }

        // 3. Ensure the allowed working sessions have 1 dedicated Live Activity when app is in foreground
        for item in working.prefix(Self.maxConcurrentCards) {
            guard UIApplication.shared.applicationState == .active else { continue }
            guard !locallyDismissedCascadeIds.contains(item.id) else { continue }
            if !hasActiveActivity(for: item.id) {
                let status = item.status.needsAction ? "WAITING_APPROVAL" : "RUNNING"
                let actionText = item.status.needsAction
                    ? String(localized: "等待用户确认")
                    : String(localized: "正在执行任务...")
                startActivity(
                    title: item.title,
                    cascadeId: item.id,
                    status: status,
                    stepCount: max(1, item.stepCount),
                    latestAction: actionText,
                    hasPendingAction: item.status.needsAction
                )
            }
        }
    }

    // MARK: - Audio Recording Live Activity

    public func startRecordingActivity(
        cascadeId: String,
        title: String,
        startDate: Date = Date()
    ) {
        guard isLiveActivityEnabled else { return }

        let generation = nextRecordingGeneration()
        isStartingRecordingActivity = true

        let attributes = AudioRecordingActivityAttributes(cascadeId: cascadeId)
        let initialContentState = AudioRecordingActivityAttributes.ContentState(
            recordingStartDate: startDate,
            isPaused: false,
            pausedDuration: 0,
            conversationTitle: title,
            cascadeId: cascadeId
        )

        recordingSnapshot = RecordingActivitySnapshot(
            activityId: Self.pendingActivityId(for: "recording"),
            cascadeId: cascadeId,
            contentState: initialContentState,
            isActive: true
        )

        bridge.enqueue(
            .startRecording(
                generation: generation,
                attributes: attributes,
                initialState: initialContentState
            )
        )
    }

    public func updateRecordingActivity(
        isPaused: Bool,
        pausedDuration: TimeInterval,
        title: String? = nil
    ) {
        guard let snapshot = recordingSnapshot, snapshot.isActive else { return }

        let startDate: Date
        if isPaused {
            startDate = snapshot.contentState.recordingStartDate
        } else {
            startDate = Date().addingTimeInterval(-pausedDuration)
        }

        let resolvedTitle = title ?? snapshot.contentState.conversationTitle
        let updatedState = AudioRecordingActivityAttributes.ContentState(
            recordingStartDate: startDate,
            isPaused: isPaused,
            pausedDuration: pausedDuration,
            conversationTitle: resolvedTitle,
            cascadeId: snapshot.cascadeId
        )

        recordingSnapshot = snapshot.updatingContentState(updatedState)
        let updateSeq = nextRecordingUpdateSeq()
        bridge.enqueue(
            .updateRecording(
                generation: recordingGeneration,
                updateSeq: updateSeq,
                state: updatedState
            )
        )
    }

    public func endRecordingActivity() {
        let generation = nextRecordingGeneration()
        isStartingRecordingActivity = false
        recordingSnapshot = nil
        bridge.enqueue(.endAllRecordings(generation: generation))
    }

    public func cleanUpRecordingActivities() {
        let generation = nextRecordingGeneration()
        isStartingRecordingActivity = false
        recordingSnapshot = nil
        bridge.enqueue(.endAllRecordings(generation: generation))
    }
}

// MARK: - MainActor ActivityManager (iOS 16.0-Safe Public Facade)

@MainActor
public final class ActivityManager {
    public static let shared = ActivityManager()

    static let maxConcurrentCards = 3

    private let coreStorage: Any?

    @available(iOS 16.1, *)
    private var core: ActivityManagerCore? {
        coreStorage as? ActivityManagerCore
    }

    public init() {
        if #available(iOS 16.1, *) {
            self.coreStorage = ActivityManagerCore()
        } else {
            self.coreStorage = nil
        }
    }

    public func markProceedDismissed(cascadeId: String, stepCount: Int) {
        guard #available(iOS 16.1, *), let core else { return }
        core.markProceedDismissed(cascadeId: cascadeId, stepCount: stepCount)
    }

    public func clearProceedDismissed(cascadeId: String) {
        guard #available(iOS 16.1, *), let core else { return }
        core.clearProceedDismissed(cascadeId: cascadeId)
    }

    public func isProceedDismissed(cascadeId: String, stepCount: Int) -> Bool {
        guard #available(iOS 16.1, *), let core else { return false }
        return core.isProceedDismissed(cascadeId: cascadeId, stepCount: stepCount)
    }

    public func startRemoteTokenObservers() {
        guard #available(iOS 16.1, *), let core else { return }
        core.startRemoteTokenObservers()
    }

    public func reconcileActiveActivities() {
        guard #available(iOS 16.1, *), let core else { return }
        core.reconcileActiveActivities()
    }

    public func ensureHydrated() async {
        guard #available(iOS 16.1, *), let core else { return }
        await core.ensureHydrated()
    }

    public func flushPendingOperations(for cascadeId: String) async {
        guard #available(iOS 16.1, *), let core else { return }
        await core.flushPendingOperations(for: cascadeId)
    }

    public var isLiveActivityEnabled: Bool {
        guard #available(iOS 16.1, *), let core else { return false }
        return core.isLiveActivityEnabled
    }

    public var currentCascadeId: String? {
        guard #available(iOS 16.1, *), let core else { return nil }
        return core.currentCascadeId
    }

    public var hasActiveActivity: Bool {
        guard #available(iOS 16.1, *), let core else { return false }
        return core.hasActiveActivity
    }

    public func hasActiveActivity(for cascadeId: String) -> Bool {
        guard #available(iOS 16.1, *), let core else { return false }
        return core.hasActiveActivity(for: cascadeId)
    }

    public func deduplicateActivities(for targetCascadeId: String? = nil) {
        guard #available(iOS 16.1, *), let core else { return }
        core.deduplicateActivities(for: targetCascadeId)
    }

    public func startActivity(
        title: String,
        cascadeId: String,
        status: String = "RUNNING",
        stepCount: Int = 1,
        latestAction: String = String(localized: "开始执行任务..."),
        runningTaskCount: Int = 0,
        runningTasks: [AgentTaskSnapshot] = [],
        activeTaskTitle: String? = nil,
        activeTaskCommand: String? = nil,
        hasPendingAction: Bool = false,
        pendingStepIndex: Int? = nil,
        pendingActionKind: String? = nil
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.startActivity(
            title: title,
            cascadeId: cascadeId,
            status: status,
            stepCount: stepCount,
            latestAction: latestAction,
            runningTaskCount: runningTaskCount,
            runningTasks: runningTasks,
            activeTaskTitle: activeTaskTitle,
            activeTaskCommand: activeTaskCommand,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: pendingStepIndex,
            pendingActionKind: pendingActionKind
        )
    }

    public func updateActivity(
        cascadeId: String? = nil,
        title: String? = nil,
        status: String,
        stepCount: Int,
        latestAction: String,
        runningTaskCount: Int = 0,
        runningTasks: [AgentTaskSnapshot] = [],
        activeTaskTitle: String? = nil,
        activeTaskCommand: String? = nil,
        hasPendingAction: Bool = false,
        pendingStepIndex: Int? = nil,
        pendingActionKind: String? = nil
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.updateActivity(
            cascadeId: cascadeId,
            title: title,
            status: status,
            stepCount: stepCount,
            latestAction: latestAction,
            runningTaskCount: runningTaskCount,
            runningTasks: runningTasks,
            activeTaskTitle: activeTaskTitle,
            activeTaskCommand: activeTaskCommand,
            hasPendingAction: hasPendingAction,
            pendingStepIndex: pendingStepIndex,
            pendingActionKind: pendingActionKind
        )
    }

    public func updateTitle(cascadeId: String, newTitle: String) {
        guard #available(iOS 16.1, *), let core else { return }
        core.updateTitle(cascadeId: cascadeId, newTitle: newTitle)
    }

    public func refreshActiveActivitiesForDisplayPreference() {
        guard #available(iOS 16.1, *), let core else { return }
        core.refreshActiveActivitiesForDisplayPreference()
    }

    public func endActivity(
        for cascadeId: String? = nil,
        finalStatus: String = "COMPLETED",
        dismissalPolicy: ActivityDismissalPolicy = .after(Date().addingTimeInterval(4)),
        suppressAutoRestart: Bool = false
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.endActivity(
            for: cascadeId,
            finalStatus: finalStatus,
            dismissalPolicy: dismissalPolicy,
            suppressAutoRestart: suppressAutoRestart
        )
    }

    public func endAllActivities(
        finalStatus: String = "CANCELLED",
        dismissalPolicy: ActivityDismissalPolicy = .immediate
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.endAllActivities(finalStatus: finalStatus, dismissalPolicy: dismissalPolicy)
    }

    public func syncWithConversations(_ conversations: [ConversationItem]) {
        guard #available(iOS 16.1, *), let core else { return }
        core.syncWithConversations(conversations)
    }

    public func startRecordingActivity(
        cascadeId: String,
        title: String,
        startDate: Date = Date()
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.startRecordingActivity(cascadeId: cascadeId, title: title, startDate: startDate)
    }

    public func updateRecordingActivity(
        isPaused: Bool,
        pausedDuration: TimeInterval,
        title: String? = nil
    ) {
        guard #available(iOS 16.1, *), let core else { return }
        core.updateRecordingActivity(isPaused: isPaused, pausedDuration: pausedDuration, title: title)
    }

    public func endRecordingActivity() {
        guard #available(iOS 16.1, *), let core else { return }
        core.endRecordingActivity()
    }

    public func cleanUpRecordingActivities() {
        guard #available(iOS 16.1, *), let core else { return }
        core.cleanUpRecordingActivities()
    }
}
