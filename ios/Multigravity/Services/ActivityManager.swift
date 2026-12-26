import Foundation
import ActivityKit
import UIKit

// MARK: - MainActor ActivityManager (Pure In-Memory Snapshot Facade)

@MainActor
public final class ActivityManager {
    public static let shared = ActivityManager()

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
    private var retainedCompletedTasks: [String: Task<Void, Never>] = [:]
    private var retainedCompletedAtByCascade: [String: Date] = [:]
    private var viewedCascadeBySession: [String: String] = [:]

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

    private struct DismissedActivityWatermark: Codable, Sendable {
        let stepCount: Int
        let lastModifiedEpoch: Double
        let dismissedAtEpoch: Double
    }

    private static let dismissedActivityWatermarksKey = "mgy.dismissedLiveActivityWatermarks.v1"
    private static let maxDismissedActivityWatermarks = 200
    /// Auto-starting a brand-new Live Activity from the conversation list is restricted to recent sessions
    /// so abandoned historical plans/questions or stale upstream flags never pop back onto Dynamic Island.
    static let autoStartNeedsActionMaxAge: TimeInterval = 6 * 3600
    static let autoStartWorkingMaxAge: TimeInterval = 12 * 3600

    private var dismissedActivityWatermarks: [String: DismissedActivityWatermark] = {
        guard let data = UserDefaults.standard.data(forKey: "mgy.dismissedLiveActivityWatermarks.v1"),
              let decoded = try? JSONDecoder().decode([String: DismissedActivityWatermark].self, from: data) else {
            return [:]
        }
        return decoded
    }()
    private var knownConversationMetaByCascade: [String: (stepCount: Int, lastModifiedEpoch: Double)] = [:]

    private func persistDismissedActivityWatermarks() {
        if dismissedActivityWatermarks.count > Self.maxDismissedActivityWatermarks {
            let keepKeys = dismissedActivityWatermarks
                .sorted { $0.value.dismissedAtEpoch > $1.value.dismissedAtEpoch }
                .prefix(Self.maxDismissedActivityWatermarks)
                .map(\.key)
            let keepSet = Set(keepKeys)
            dismissedActivityWatermarks = dismissedActivityWatermarks.filter { keepSet.contains($0.key) }
        }
        if let data = try? JSONEncoder().encode(dismissedActivityWatermarks) {
            UserDefaults.standard.set(data, forKey: Self.dismissedActivityWatermarksKey)
        }
    }

    public func recordDismissedActivityWatermark(cascadeId: String, stepCount: Int, lastModified: Date?) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        let known = knownConversationMetaByCascade[cid]
        let effectiveSteps = max(0, max(stepCount, known?.stepCount ?? 0))
        let modEpoch = max(lastModified?.timeIntervalSince1970 ?? 0, known?.lastModifiedEpoch ?? 0)
        dismissedActivityWatermarks[cid] = DismissedActivityWatermark(
            stepCount: effectiveSteps,
            lastModifiedEpoch: modEpoch,
            dismissedAtEpoch: Date().timeIntervalSince1970
        )
        locallyDismissedCascadeIds.insert(cid)
        persistDismissedActivityWatermarks()
    }

    public func clearDismissedActivityWatermark(for cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        locallyDismissedCascadeIds.remove(cid)
        if dismissedActivityWatermarks.removeValue(forKey: cid) != nil {
            persistDismissedActivityWatermarks()
        }
    }

    public func isDismissedForCurrentState(cascadeId: String, stepCount: Int, lastModified: Date?) -> Bool {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return false }
        if let wm = dismissedActivityWatermarks[cid] {
            let progressedBySteps = stepCount > wm.stepCount
            let modEpoch = lastModified?.timeIntervalSince1970 ?? 0
            let progressedByTime = wm.lastModifiedEpoch > 0 && modEpoch > wm.lastModifiedEpoch + 2.0
            if progressedBySteps || progressedByTime {
                dismissedActivityWatermarks.removeValue(forKey: cid)
                locallyDismissedCascadeIds.remove(cid)
                persistDismissedActivityWatermarks()
                return false
            }
            return true
        }
        return locallyDismissedCascadeIds.contains(cid)
    }

    public func knownLastModified(for cascadeId: String) -> Date? {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let epoch = knownConversationMetaByCascade[cid]?.lastModifiedEpoch, epoch > 0 else { return nil }
        return Date(timeIntervalSince1970: epoch)
    }

    public func markProceedDismissed(cascadeId: String, stepCount: Int) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        dismissedProceedSteps[cid] = max(0, stepCount)
        UserDefaults.standard.set(dismissedProceedSteps, forKey: Self.dismissedProceedStepsKey)
        recordDismissedActivityWatermark(cascadeId: cid, stepCount: stepCount, lastModified: knownLastModified(for: cid))
    }

    public func clearProceedDismissed(cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        if dismissedProceedSteps.removeValue(forKey: cid) != nil {
            UserDefaults.standard.set(dismissedProceedSteps, forKey: Self.dismissedProceedStepsKey)
        }
        clearDismissedActivityWatermark(for: cid)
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

    func applyAuthorizationState(_ enabled: Bool) {
        let previous = cachedAuthorizationEnabled
        cachedAuthorizationEnabled = enabled
        if previous != enabled {
            PushNotificationManager.shared.handleLiveActivityAuthorizationChange(enabled)
        }
        if enabled {
            didCleanupWhileDisabled = false
        } else if previous != false {
            endAllActivities(finalStatus: "CANCELLED", dismissalPolicy: .immediate)
            endRecordingActivity()
            didCleanupWhileDisabled = true
        }
    }

    func applyReconcileResult(
        _ result: ReconcileSnapshotResult,
        reportTokens: Bool,
        startGlobalEndAllGen: UInt64,
        startCascadeGens: [String: UInt64],
        startRecordingGen: UInt64
    ) {
        let previousAuth = cachedAuthorizationEnabled
        cachedAuthorizationEnabled = result.isAuthorized
        if previousAuth != result.isAuthorized {
            PushNotificationManager.shared.handleLiveActivityAuthorizationChange(result.isAuthorized)
        }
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
                    clearRetainedCompletion(for: cid)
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
                reconcileRetainedStateIfNeeded(for: entry.snapshot)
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

    func applySystemActivityAlive(snapshot: AgentActivitySnapshot, tokenHex: String?) {
        let cid = snapshot.cascadeId
        locallyDismissedCascadeIds.remove(cid)
        didCleanupWhileDisabled = false
        let resolvedSnapshot: AgentActivitySnapshot
        if let existing = activeSnapshotsByCascade[cid],
           existing.activityId == snapshot.activityId,
           existing.contentState.lastUpdated.timeIntervalSinceReferenceDate > snapshot.contentState.lastUpdated.timeIntervalSinceReferenceDate {
            // Preserve newer optimistic state already enqueued by MainActor.
            resolvedSnapshot = snapshot.updatingContentState(existing.contentState)
        } else {
            resolvedSnapshot = snapshot
        }
        activeSnapshotsByCascade[cid] = resolvedSnapshot
        if activityStartDates[cid] == nil, let startedAt = resolvedSnapshot.contentState.startedAt {
            activityStartDates[cid] = startedAt
        }
        if let hex = tokenHex {
            PushNotificationManager.shared.updateLiveActivityToken(
                cascadeId: cid,
                tokenHex: hex,
                gatewayId: resolvedSnapshot.gatewayId
            )
        }
        reconcileRetainedStateIfNeeded(for: resolvedSnapshot)
    }

    func applyLiveActivityToken(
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

    func applyStartSucceeded(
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

    func applyStartFailed(cascadeId: String, generation: UInt64, globalGen: UInt64) {
        if cascadeGenerationByCascade[cascadeId] == generation {
            startingCascadeIds.remove(cascadeId)
        }
        guard cascadeGenerationByCascade[cascadeId] == generation,
              globalEndAllGeneration == globalGen else { return }
        activeSnapshotsByCascade.removeValue(forKey: cascadeId)
        activityStartDates.removeValue(forKey: cascadeId)
        clearRetainedCompletion(for: cascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: cascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: cascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: cascadeId)
        lastPushDateByCascade.removeValue(forKey: cascadeId)
    }

    func applyStartCancelled(cascadeId: String, generation: UInt64) {
        if cascadeGenerationByCascade[cascadeId] == generation {
            startingCascadeIds.remove(cascadeId)
        }
    }

    func applyActivityEnded(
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

        let endedSnapshot = activeSnapshotsByCascade.removeValue(forKey: cascadeId)
        activityStartDates.removeValue(forKey: cascadeId)
        clearRetainedCompletion(for: cascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: cascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: cascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: cascadeId)
        lastPushDateByCascade.removeValue(forKey: cascadeId)
        if wasDismissed {
            let steps = endedSnapshot?.contentState.stepCount ?? 0
            recordDismissedActivityWatermark(cascadeId: cascadeId, stepCount: steps, lastModified: knownLastModified(for: cascadeId))
            PushNotificationManager.shared.clearLiveActivityToken(cascadeId: cascadeId, gatewayId: endedSnapshot?.gatewayId)
        } else {
            PushNotificationManager.shared.dropCachedLiveActivityToken(cascadeId: cascadeId)
        }
    }

    func applyRecordingStartSucceeded(generation: UInt64, snapshot: RecordingActivitySnapshot) {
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

    func applyRecordingStartFailed(generation: UInt64) {
        guard recordingGeneration == generation else { return }
        isStartingRecordingActivity = false
        recordingSnapshot = nil
    }

    func applyRecordingStartCancelled(generation: UInt64) {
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

        // Cap concurrent cards: retained completed/failed cards yield first to ANY active run;
        // otherwise needs-action sessions outrank routine running sessions.
        if activeSnapshotsByCascade.count >= Self.maxConcurrentCards {
            let retainedVictim = activeSnapshotsByCascade.keys
                .filter { isRetainedCompleted(for: $0) }
                .min {
                    let lhs = retainedCompletedAtByCascade[$0]?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude
                    let rhs = retainedCompletedAtByCascade[$1]?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude
                    return lhs < rhs
                }
            if let victim = retainedVictim {
                let victimStatus = activeSnapshotsByCascade[victim]?.contentState.status ?? "COMPLETED"
                endActivity(for: victim, finalStatus: victimStatus, dismissalPolicy: .immediate)
            } else {
                guard hasPendingAction else { return }
                let victim = activeSnapshotsByCascade
                    .filter { !$0.value.contentState.hasPendingAction }
                    .min {
                        let lhs = activityStartDates[$0.key]?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude
                        let rhs = activityStartDates[$1.key]?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude
                        return lhs < rhs
                    }?.key
                guard let victim else { return }
                endActivity(for: victim, finalStatus: "COMPLETED", dismissalPolicy: .immediate)
            }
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
        if !LiveActivityRetentionPolicy.shouldRetainTerminalStatus(status) {
            clearRetainedCompletion(for: cidKey)
        }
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

    private func clearRetainedCompletion(for cascadeId: String) {
        retainedCompletedTasks.removeValue(forKey: cascadeId)?.cancel()
        retainedCompletedAtByCascade.removeValue(forKey: cascadeId)
    }

    public func isRetainedCompleted(for cascadeId: String) -> Bool {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return false }
        if retainedCompletedAtByCascade[cid] != nil {
            return true
        }
        if let snap = activeSnapshotsByCascade[cid] {
            return LiveActivityRetentionPolicy.shouldRetainTerminalStatus(snap.contentState.status)
        }
        return false
    }

    public func isConversationViewed(_ cascadeId: String) -> Bool {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return false }
        return viewedCascadeBySession.values.contains(cid)
    }

    /// Idempotent session-keyed visibility tracking for mounted `ChatView` instances.
    /// Entering or promoting a conversation immediately dismisses any retained COMPLETED/FAILED Live Activity.
    public func setViewedConversation(sessionKey: String, cascadeId: String?) {
        let key = sessionKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return }
        let cid = (cascadeId ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty,
              !cid.hasPrefix("local_draft_"),
              !cid.hasPrefix("draft_") else {
            viewedCascadeBySession.removeValue(forKey: key)
            return
        }
        viewedCascadeBySession[key] = cid
        dismissCompletedActivityIfRead(for: cid)
    }

    public func clearViewedConversation(sessionKey: String) {
        let key = sessionKey.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !key.isEmpty else { return }
        viewedCascadeBySession.removeValue(forKey: key)
    }

    /// Immediately dismisses a retained COMPLETED/FAILED Live Activity when the conversation is
    /// opened or marked read. Active running / approval Live Activities are never affected.
    public func dismissCompletedActivityIfRead(for cascadeId: String) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty, isRetainedCompleted(for: cid) else { return }
        let finalStatus = activeSnapshotsByCascade[cid]?.contentState.status ?? "COMPLETED"
        endActivity(for: cid, finalStatus: finalStatus, dismissalPolicy: .immediate)
    }

    private func armRetainedCompletionTimer(for cascadeId: String, finalStatus: String, duration: TimeInterval) {
        retainedCompletedTasks.removeValue(forKey: cascadeId)?.cancel()
        guard duration > 0.1 else {
            endActivity(for: cascadeId, finalStatus: finalStatus, dismissalPolicy: .immediate)
            return
        }
        let delayNs = UInt64(duration * 1_000_000_000)
        retainedCompletedTasks[cascadeId] = Task { @MainActor [weak self] in
            try? await Task.sleep(nanoseconds: delayNs)
            guard let self, !Task.isCancelled else { return }
            self.retainedCompletedTasks.removeValue(forKey: cascadeId)
            guard self.isRetainedCompleted(for: cascadeId) else { return }
            self.endActivity(for: cascadeId, finalStatus: finalStatus, dismissalPolicy: .immediate)
        }
    }

    private func reconcileRetainedStateIfNeeded(for snapshot: AgentActivitySnapshot) {
        let cid = snapshot.cascadeId
        let status = snapshot.contentState.status
        guard LiveActivityRetentionPolicy.shouldRetainTerminalStatus(status) else {
            clearRetainedCompletion(for: cid)
            return
        }
        if UIApplication.shared.applicationState == .active && isConversationViewed(cid) {
            endActivity(for: cid, finalStatus: status, dismissalPolicy: .immediate)
            return
        }
        let remaining = LiveActivityRetentionPolicy.remainingRetentionSeconds(
            completedAt: snapshot.contentState.lastUpdated
        )
        if remaining <= 0 {
            endActivity(for: cid, finalStatus: status, dismissalPolicy: .immediate)
            return
        }
        if retainedCompletedAtByCascade[cid] == nil {
            retainedCompletedAtByCascade[cid] = snapshot.contentState.lastUpdated
        }
        if retainedCompletedTasks[cid] == nil {
            armRetainedCompletionTimer(for: cid, finalStatus: status, duration: remaining)
        }
    }

    /// Transitions an active Live Activity to a retained COMPLETED/FAILED state (keeping Dynamic
    /// Island and Lock Screen showing the checkmark/error badge for 60s) unless the user is
    /// already viewing the conversation in foreground or the terminal status is CANCELLED.
    public func completeActivity(
        for cascadeId: String,
        finalStatus: String = "COMPLETED",
        stepCount: Int? = nil,
        title: String? = nil
    ) {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty, hasActiveActivity(for: cid) else { return }

        let normalizedStatus = finalStatus.trimmingCharacters(in: .whitespacesAndNewlines).uppercased()
        let viewedNow = UIApplication.shared.applicationState == .active && isConversationViewed(cid)
        guard LiveActivityRetentionPolicy.shouldRetainTerminalStatus(normalizedStatus), !viewedNow else {
            endActivity(for: cid, finalStatus: normalizedStatus, dismissalPolicy: .immediate)
            return
        }

        if retainedCompletedAtByCascade[cid] != nil {
            if retainedCompletedTasks[cid] == nil {
                let remaining = LiveActivityRetentionPolicy.remainingRetentionSeconds(
                    completedAt: retainedCompletedAtByCascade[cid] ?? Date()
                )
                armRetainedCompletionTimer(for: cid, finalStatus: normalizedStatus, duration: remaining)
            }
            return
        }

        let snapshot = activeSnapshotsByCascade[cid]
        let resolvedSteps = max(1, stepCount ?? snapshot?.contentState.stepCount ?? 1)
        let resolvedTitle = title ?? snapshot?.contentState.conversationTitle
        retainedCompletedAtByCascade[cid] = Date()
        updateActivity(
            cascadeId: cid,
            title: resolvedTitle,
            status: normalizedStatus,
            stepCount: resolvedSteps,
            latestAction: Self.localizedEndSummary(for: normalizedStatus),
            runningTaskCount: 0,
            runningTasks: [],
            activeTaskTitle: nil,
            activeTaskCommand: nil,
            hasPendingAction: false,
            pendingStepIndex: nil,
            pendingActionKind: nil
        )
        armRetainedCompletionTimer(
            for: cid,
            finalStatus: normalizedStatus,
            duration: LiveActivityRetentionPolicy.completedRetentionSeconds
        )
    }

    public func endActivity(
        for cascadeId: String? = nil,
        finalStatus: String = "COMPLETED",
        dismissalPolicy: ActivityUIDismissalPolicy? = nil,
        suppressAutoRestart: Bool = false
    ) {
        let resolvedPolicy = dismissalPolicy
            ?? (finalStatus.trimmingCharacters(in: .whitespacesAndNewlines).uppercased() == "CANCELLED"
                ? .immediate
                : .after(Date().addingTimeInterval(4)))
        guard let targetCascadeId = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines),
              !targetCascadeId.isEmpty else {
            endAllActivities(finalStatus: finalStatus, dismissalPolicy: resolvedPolicy)
            return
        }

        let generation = nextCascadeGeneration(for: targetCascadeId)
        startingCascadeIds.remove(targetCascadeId)
        let endedSnapshot = activeSnapshotsByCascade.removeValue(forKey: targetCascadeId)
        activityStartDates.removeValue(forKey: targetCascadeId)
        clearRetainedCompletion(for: targetCascadeId)
        pendingThrottledUpdateTasks.removeValue(forKey: targetCascadeId)?.cancel()
        pendingThrottledStates.removeValue(forKey: targetCascadeId)
        lastPushedSignatureByCascade.removeValue(forKey: targetCascadeId)
        lastPushDateByCascade.removeValue(forKey: targetCascadeId)
        if suppressAutoRestart {
            let steps = endedSnapshot?.contentState.stepCount ?? 0
            recordDismissedActivityWatermark(
                cascadeId: targetCascadeId,
                stepCount: steps,
                lastModified: knownLastModified(for: targetCascadeId)
            )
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
                dismissalPolicy: SendableDismissalPolicy(value: resolvedPolicy)
            )
        )
    }

    public func endAllActivities(
        finalStatus: String = "CANCELLED",
        dismissalPolicy: ActivityUIDismissalPolicy = .immediate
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
        for (_, t) in retainedCompletedTasks { t.cancel() }
        retainedCompletedTasks.removeAll()
        retainedCompletedAtByCascade.removeAll()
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
                dismissalPolicy: SendableDismissalPolicy(value: dismissalPolicy)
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
        for item in conversations where !item.isDraft && !item.isSubagent {
            knownConversationMetaByCascade[item.id] = (
                stepCount: max(0, item.stepCount),
                lastModifiedEpoch: item.lastModified?.timeIntervalSince1970 ?? 0
            )
        }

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
                    if isProceedSuppressed {
                        endActivity(
                            for: cid,
                            finalStatus: "COMPLETED",
                            dismissalPolicy: .immediate,
                            suppressAutoRestart: true
                        )
                        continue
                    }
                    if item.status.isCancelled {
                        endActivity(for: cid, finalStatus: "CANCELLED", dismissalPolicy: .immediate)
                        continue
                    }
                    let finalStatus = item.status.isError ? "FAILED" : "COMPLETED"
                    let viewedLocally = UIApplication.shared.applicationState == .active && isConversationViewed(cid)
                    if isRetainedCompleted(for: cid) {
                        let retainedAt = retainedCompletedAtByCascade[cid] ?? snapshot.contentState.lastUpdated
                        if LiveActivityRetentionPolicy.shouldDismissRetainedForReadSync(
                            isError: item.status.isError,
                            isUnread: item.isUnread,
                            lastUserViewDate: item.lastUserViewDate,
                            retainedAt: retainedAt,
                            isViewedInForeground: viewedLocally
                        ) {
                            endActivity(for: cid, finalStatus: finalStatus, dismissalPolicy: .immediate)
                        }
                        continue
                    }
                    if let startedAt = activityStartDates[cid],
                       now.timeIntervalSince(startedAt) < Self.optimisticStartGraceSeconds {
                        continue
                    }
                    let alreadyReadRef = item.lastModified ?? now
                    let alreadyRead = LiveActivityRetentionPolicy.shouldDismissRetainedForReadSync(
                        isError: item.status.isError,
                        isUnread: item.isUnread,
                        lastUserViewDate: item.lastUserViewDate,
                        retainedAt: alreadyReadRef,
                        isViewedInForeground: viewedLocally
                    )
                    if alreadyRead {
                        endActivity(for: cid, finalStatus: finalStatus, dismissalPolicy: .immediate)
                    } else {
                        completeActivity(
                            for: cid,
                            finalStatus: finalStatus,
                            stepCount: item.stepCount,
                            title: item.title
                        )
                    }
                } else {
                    if isRetainedCompleted(for: cid) {
                        let activeStatus = item.status.needsAction ? "WAITING_APPROVAL" : "RUNNING"
                        let activeAction = item.status.needsAction
                            ? String(localized: "等待用户确认")
                            : String(localized: "正在执行任务...")
                        updateActivity(
                            cascadeId: cid,
                            title: item.title,
                            status: activeStatus,
                            stepCount: max(1, item.stepCount),
                            latestAction: activeAction,
                            hasPendingAction: item.status.needsAction
                        )
                    } else {
                        let currentTitle = snapshot.contentState.conversationTitle.trimmingCharacters(in: .whitespacesAndNewlines)
                        let incomingTitle = item.title.trimmingCharacters(in: .whitespacesAndNewlines)
                        if (currentTitle.isEmpty || currentTitle == "未命名会话" || currentTitle == "Multigravity Agent"),
                           !incomingTitle.isEmpty, incomingTitle != "未命名会话" {
                            updateTitle(cascadeId: cid, newTitle: incomingTitle)
                        }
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
        func isFreshForAutoStart(_ item: ConversationItem) -> Bool {
            guard let mod = item.lastModified else { return true }
            let age = now.timeIntervalSince(mod)
            if item.isWorking {
                return age <= Self.autoStartWorkingMaxAge
            }
            return age <= Self.autoStartNeedsActionMaxAge
        }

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
            if !hasActiveActivity(for: item.id) {
                guard isFreshForAutoStart(item) else { continue }
                guard !isDismissedForCurrentState(cascadeId: item.id, stepCount: item.stepCount, lastModified: item.lastModified) else { continue }
            }
            working.append(item)
        }
        working.sort {
            if $0.status.needsAction != $1.status.needsAction { return $0.status.needsAction }
            return ($0.lastModified?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude) > ($1.lastModified?.timeIntervalSinceReferenceDate ?? -.greatestFiniteMagnitude)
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
            guard !isDismissedForCurrentState(cascadeId: item.id, stepCount: item.stepCount, lastModified: item.lastModified) else { continue }
            guard isFreshForAutoStart(item) else { continue }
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
        startDate: Date = Date(),
        actionToken: String? = nil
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
            cascadeId: cascadeId,
            actionToken: actionToken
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
            cascadeId: snapshot.cascadeId,
            actionToken: snapshot.contentState.actionToken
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
