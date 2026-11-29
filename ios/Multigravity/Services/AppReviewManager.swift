import Foundation
import StoreKit
import UIKit

/// 原生 App Store 评分触发管理器（StoreKit `AppStore.requestReview(in:)`）。
///
/// 设计原则：
/// 1. 零 UI 侵入：不弹自定义引导框、不做“喜欢/不喜欢”分流（严格遵守 App Store 审核规范）。
/// 2. 只在用户刚经历明确正向“爽点”后的安静空窗触发：
///    - 手机前台见证 Agent 无报错跑完一轮有效回复（含工具调用或远程审批/Proceed 后交付权重更高）
///    - 锁屏快捷审批/Proceed 成功，下次平静回到会话列表时自然承接
///    - 点击「任务完成」推送进入已结束且无报错的会话验收结果
///    - 手机远程一键 Git Commit / Push 成功并关闭提交弹窗
///    - 导出/保存或分享对话长图或 Token 报告卡片并关闭预览弹窗
/// 3. 强情绪保护与防打扰：
///    - 演示模式 / 未配对时彻底静默（连计分都不做，避免干扰 App Review 或抓图）
///    - 新用户保护：距首次真实使用满 18h、累计跨 ≥ 2 个活跃自然日、有效爽点闭环 ≥ 2 次且积分 ≥ 4
///    - 报错、用户主动取消任务、撤销回滚、锁屏审批失败、语音异常断开等负面摩擦事件后进入 15 分钟情绪冷却期
///    - 键盘弹出、任意弹窗/Sheet 遮挡、通话/录音中、有未发送草稿、任务运行中均不打扰
///    - 珍惜苹果 365 天 3 次配额：每个 App 版本最多请求 1 次，且两次请求至少间隔 90 天
@MainActor
public final class AppReviewManager {
    public static let shared = AppReviewManager()

    public enum HighValueMoment: String {
        case gitCommitSucceeded
        case shareCardExported

        var score: Int { 3 }
    }

    public enum BackgroundDelightMoment: String {
        case remoteQuickApproval
        case remoteQuickProceed

        var score: Int { 2 }
    }

    // MARK: - Tuning Thresholds

    private enum Config {
        /// 首次真实已配对使用后至少等待 18 小时（配合 `minActiveDays = 2` 保证跨自然日且不误杀次日早高峰用户）。
        static let minAgeSinceFirstUse: TimeInterval = 18 * 3600
        /// 至少在 2 个不同自然日活跃使用过。
        static let minActiveDays: Int = 2
        /// 累计正向爽点积分阈值（2 次工具/审批/推送验收 `2+2=4`，或 1 次 Commit/分享卡 + 1 次普通完结 `3+1=4`）。
        static let minDelightScore: Int = 4
        /// 至少累计 2 次有效正向爽点闭环（前台完结、锁屏/应用内审批、推送验收、Git Commit、分享卡导出均计入）。
        static let minDelightLoops: Int = 2
        /// 前台完结/推送验收后的静置延迟，让用户先扫完核心结论同时减少碎屏锁屏误取消。
        static let turnCompletedDelay: TimeInterval = 1.8
        /// 两次实际调用 `AppStore.requestReview` 之间的最小冷却期（对齐苹果 365 天 3 次配额）。
        static let promptCooldown: TimeInterval = 90 * 24 * 3600
        /// 遭遇错误、取消任务、撤销改动、审批失败等摩擦后的情绪冷却期。
        static let frictionCooldown: TimeInterval = 15 * 60
        /// 挂起等待关闭弹窗/看完长回复返回列表的爽点有效期（90 秒，覆盖阅读 Diff/长文后再返回列表的节奏）。
        static let pendingMomentTTL: TimeInterval = 90
        /// 后台/锁屏爽点持久化承接有效期（6 小时内下次打开列表页平静承接）。
        static let backgroundDelightTTL: TimeInterval = 6 * 3600
        /// 点击「任务完成」推送后等待该会话拉取最新快照完成验收的内存窗口。
        static let completionPushWindowTTL: TimeInterval = 45
    }

    private enum Keys {
        static let firstPairedUseAt = "antigravity.review.first_paired_use_at"
        static let activeDays = "antigravity.review.active_days"
        static let delightScore = "antigravity.review.delight_score"
        /// 沿用旧 key 持久化有效正向爽点闭环次数，平滑继承 1.2.7–1.2.9 老用户累计进度。
        static let completedDelightLoops = "antigravity.review.completed_turns_count"
        static let lastPromptedAt = "antigravity.review.last_prompted_at"
        static let lastPromptedVersion = "antigravity.review.last_prompted_version"
        static let bgDelightAt = "antigravity.review.bg_delight_at"
        static let bgDelightReason = "antigravity.review.bg_delight_reason"
    }

    private struct PendingMoment {
        let reason: String
        let createdAt: Date
    }

    private struct PendingCompletionPush {
        let cascadeId: String
        let openedAt: Date
    }

    private let defaults = UserDefaults.standard
    private var isKeyboardVisible: Bool = false
    private var lastFrictionAt: Date = .distantPast
    private var hasRequestedInCurrentLaunch: Bool = false
    private var pendingMoment: PendingMoment?
    private var pendingCompletionPush: PendingCompletionPush?
    private var scheduledPromptTask: Task<Void, Never>?
    private var lastTurnCompletionKey: String = ""
    private var lastInAppApprovalRecord: (cascadeId: String, at: Date)?

    private static let dayFormatter: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    private init() {
        NotificationCenter.default.addObserver(
            forName: UIResponder.keyboardWillShowNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.isKeyboardVisible = true
                // 用户刚拉起键盘准备打字：立刻取消当前排队的延时弹窗，绝不打断输入
                self?.cancelScheduledPrompt()
            }
        }

        NotificationCenter.default.addObserver(
            forName: UIResponder.keyboardWillHideNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.isKeyboardVisible = false
            }
        }

        NotificationCenter.default.addObserver(
            forName: UIApplication.willResignActiveNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            Task { @MainActor [weak self] in
                self?.cancelScheduledPrompt()
            }
        }
    }

    // MARK: - Eligibility Helpers

    private var isRealPairedSession: Bool {
        let settings = AppSettings.shared
        return settings.isPaired && !settings.isDemoMode && !DemoGateway.isEnabled
    }

    private var currentAppVersion: String {
        (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? "0"
    }

    private var firstPairedUseAt: Date? {
        let ts = defaults.double(forKey: Keys.firstPairedUseAt)
        return ts > 0 ? Date(timeIntervalSince1970: ts) : nil
    }

    private var activeDays: [String] {
        defaults.stringArray(forKey: Keys.activeDays) ?? []
    }

    private var delightScore: Int {
        defaults.integer(forKey: Keys.delightScore)
    }

    private var completedDelightLoops: Int {
        defaults.integer(forKey: Keys.completedDelightLoops)
    }

    private var lastPromptedAt: Date? {
        let ts = defaults.double(forKey: Keys.lastPromptedAt)
        return ts > 0 ? Date(timeIntervalSince1970: ts) : nil
    }

    private var lastPromptedVersion: String? {
        defaults.string(forKey: Keys.lastPromptedVersion)
    }

    private var unconsumedBackgroundDelight: (reason: String, at: Date)? {
        let ts = defaults.double(forKey: Keys.bgDelightAt)
        guard ts > 0 else { return nil }
        let at = Date(timeIntervalSince1970: ts)
        let age = Date().timeIntervalSince(at)
        guard age >= 0, age <= Config.backgroundDelightTTL else {
            clearBackgroundDelight()
            return nil
        }
        let reason = defaults.string(forKey: Keys.bgDelightReason) ?? "background_delight"
        return (reason, at)
    }

    private func persistBackgroundDelight(reason: String) {
        defaults.set(Date().timeIntervalSince1970, forKey: Keys.bgDelightAt)
        defaults.set(reason, forKey: Keys.bgDelightReason)
    }

    private func clearBackgroundDelight() {
        defaults.removeObject(forKey: Keys.bgDelightAt)
        defaults.removeObject(forKey: Keys.bgDelightReason)
    }

    // MARK: - Public Recording API

    /// 在 App 启动/回前台/配对成功后记录真实活跃日。
    public func recordActiveDayIfEligible() {
        guard isRealPairedSession else { return }
        let now = Date()
        if firstPairedUseAt == nil {
            defaults.set(now.timeIntervalSince1970, forKey: Keys.firstPairedUseAt)
        }
        let today = Self.dayFormatter.string(from: now)
        var days = activeDays
        if !days.contains(today) {
            days.append(today)
            if days.count > 30 {
                days = Array(days.suffix(30))
            }
            defaults.set(days, forKey: Keys.activeDays)
        }
    }

    /// 负面体验（报错、手动取消任务、撤销回滚、推送/审批失败、语音异常断开）时调用：
    /// 清除所有排队中与挂起的弹窗机会，并进入情绪冷却期。
    public func recordFriction() {
        lastFrictionAt = Date()
        pendingMoment = nil
        pendingCompletionPush = nil
        clearBackgroundDelight()
        cancelScheduledPrompt()
        debugLog("recordFriction -> cleared pending/bg delight, cooldown 15m")
    }

    /// 取消当前正在倒计时的延迟触发（例如用户开始输入或切走，不扣除已累计的爽点分）。
    public func cancelScheduledPrompt() {
        scheduledPromptTask?.cancel()
        scheduledPromptTask = nil
    }

    /// 记录用户点击了「任务完成 (`antigravity_complete`)」推送准备验收该会话。
    public func markOpenedFromCompletionPush(cascadeId: String) {
        guard isRealPairedSession else { return }
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cid.isEmpty else { return }
        recordActiveDayIfEligible()
        pendingCompletionPush = PendingCompletionPush(cascadeId: cid, openedAt: Date())
        debugLog("markOpenedFromCompletionPush(cid: \(cid.prefix(8)))")
    }

    /// 校验并消费最近一次「任务完成」推送标记（仅在对应会话快照确认已结束且无报错时调用）。
    public func consumeCompletionPushIfMatching(cascadeId: String) -> Bool {
        guard let pending = pendingCompletionPush else { return false }
        let age = Date().timeIntervalSince(pending.openedAt)
        guard age >= 0, age <= Config.completionPushWindowTTL else {
            pendingCompletionPush = nil
            return false
        }
        guard pending.cascadeId == cascadeId else { return false }
        pendingCompletionPush = nil
        return true
    }

    /// 记录锁屏快捷审批 / Proceed 在后台成功回执：记分 + 记闭环 + 持久化待列表页平静承接。
    public func recordBackgroundDelight(_ moment: BackgroundDelightMoment, cascadeId: String) {
        guard isRealPairedSession else { return }
        recordActiveDayIfEligible()

        let nextScore = delightScore + moment.score
        let nextLoops = completedDelightLoops + 1
        defaults.set(nextScore, forKey: Keys.delightScore)
        defaults.set(nextLoops, forKey: Keys.completedDelightLoops)
        persistBackgroundDelight(reason: moment.rawValue)
        debugLog("recordBackgroundDelight(\(moment.rawValue), cid: \(cascadeId.prefix(8))) -> score=\(nextScore), loops=\(nextLoops)")
    }

    /// 记录用户在应用内点击「允许 / 继续执行」成功：即使点完立刻锁屏也能累计爽点与闭环，不打断运行中的任务。
    public func recordInAppApprovalSucceeded(cascadeId: String) {
        guard isRealPairedSession else { return }
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        let now = Date()
        if let last = lastInAppApprovalRecord, last.cascadeId == cid, now.timeIntervalSince(last.at) < 10 {
            return
        }
        lastInAppApprovalRecord = (cid, now)
        recordActiveDayIfEligible()

        let nextScore = delightScore + 1
        let nextLoops = completedDelightLoops + 1
        defaults.set(nextScore, forKey: Keys.delightScore)
        defaults.set(nextLoops, forKey: Keys.completedDelightLoops)
        persistBackgroundDelight(reason: "in_app_approval")
        debugLog("recordInAppApprovalSucceeded(cid: \(cid.prefix(8))) -> score=\(nextScore), loops=\(nextLoops)")
    }

    /// 记录用户在前台见证 Agent 无报错完成一轮有效回复，或通过完成推送验收结果。
    public func recordTurnCompleted(
        cascadeId: String,
        anchorMessageId: String,
        usedTools: Bool,
        afterRemoteApproval: Bool,
        reason: String = "turn_completed",
        bonusOverride: Int? = nil,
        isQuietCheck: @escaping @MainActor () -> Bool
    ) {
        guard isRealPairedSession else { return }
        guard !cascadeId.isEmpty, !anchorMessageId.isEmpty else { return }

        let dedupKey = "\(cascadeId)|\(anchorMessageId)"
        guard dedupKey != lastTurnCompletionKey else { return }
        lastTurnCompletionKey = dedupKey

        recordActiveDayIfEligible()

        let bonus = bonusOverride ?? ((usedTools || afterRemoteApproval) ? 2 : 1)
        let nextScore = delightScore + bonus
        let nextLoops = completedDelightLoops + 1
        defaults.set(nextScore, forKey: Keys.delightScore)
        defaults.set(nextLoops, forKey: Keys.completedDelightLoops)

        if let blocker = eligibilityBlocker() {
            debugLog("recordTurnCompleted(\(reason)) score=\(nextScore), loops=\(nextLoops) -> blocked: \(blocker)")
            return
        }

        // 暂存 90 秒窗口：若用户细看回复/Diff 后再点返回会话列表，也能在列表空窗顺滑接住
        pendingMoment = PendingMoment(reason: reason, createdAt: Date())

        // 留出 1.8 秒让用户先扫完回复核心结果，期间若开始打字/弹窗/报错/锁屏会自动取消
        schedulePrompt(after: Config.turnCompletedDelay, reason: reason, extraQuietCheck: isQuietCheck)
    }

    /// 记录高价值闭环爽点（远程 Git Commit/Push 成功、对话长图或 Token 报告卡片导出/分享成功）。
    public func recordHighValueDelight(_ moment: HighValueMoment, deferUntilDismiss: Bool) {
        guard isRealPairedSession else { return }
        recordActiveDayIfEligible()

        let nextScore = delightScore + moment.score
        let nextLoops = completedDelightLoops + 1
        defaults.set(nextScore, forKey: Keys.delightScore)
        defaults.set(nextLoops, forKey: Keys.completedDelightLoops)

        if let blocker = eligibilityBlocker() {
            debugLog("recordHighValueDelight(\(moment.rawValue)) score=\(nextScore), loops=\(nextLoops) -> blocked: \(blocker)")
            return
        }

        if deferUntilDismiss {
            pendingMoment = PendingMoment(reason: moment.rawValue, createdAt: Date())
            debugLog("recordHighValueDelight(\(moment.rawValue)) deferred until sheet dismiss (score=\(nextScore), loops=\(nextLoops))")
        } else {
            pendingMoment = PendingMoment(reason: moment.rawValue, createdAt: Date())
            schedulePrompt(after: 1.2, reason: moment.rawValue, extraQuietCheck: nil)
        }
    }

    /// 当承载高爽点操作的 Sheet 关闭、或用户从刚跑完的会话返回主列表时调用，
    /// 在画面稳定无遮挡后释放挂起的原生评分弹窗（若无短期挂起项则顺手检查未消费的后台锁屏爽点）。
    public func flushPendingPromptIfReady(
        delay: TimeInterval = 0.9,
        isQuietCheck: (@MainActor () -> Bool)? = nil
    ) {
        if let pending = pendingMoment {
            let age = Date().timeIntervalSince(pending.createdAt)
            if age >= 0, age <= Config.pendingMomentTTL {
                if let blocker = eligibilityBlocker() {
                    debugLog("flushPendingPromptIfReady(\(pending.reason)) -> blocked: \(blocker)")
                    pendingMoment = nil
                    return
                }
                schedulePrompt(after: delay, reason: pending.reason, extraQuietCheck: isQuietCheck)
                return
            } else {
                pendingMoment = nil
            }
        }

        flushBackgroundDelightIfReady(delay: max(delay, 1.1), isQuietCheck: isQuietCheck)
    }

    /// 当用户平静打开 App 停在无遮挡的会话列表页时，承接 6 小时内未消费的锁屏审批/应用内审批爽点。
    public func flushBackgroundDelightIfReady(
        delay: TimeInterval = 1.2,
        isQuietCheck: (@MainActor () -> Bool)? = nil
    ) {
        guard let bg = unconsumedBackgroundDelight else { return }
        if let blocker = eligibilityBlocker() {
            debugLog("flushBackgroundDelightIfReady(\(bg.reason)) -> blocked: \(blocker)")
            return
        }
        schedulePrompt(after: delay, reason: bg.reason, extraQuietCheck: isQuietCheck)
    }

    // MARK: - Core Gate & Invocation

    private func eligibilityBlocker() -> String? {
        guard isRealPairedSession else { return "not_paired_or_demo" }
        guard !hasRequestedInCurrentLaunch else { return "already_requested_this_launch" }

        let now = Date()
        let sinceFriction = now.timeIntervalSince(lastFrictionAt)
        if sinceFriction < Config.frictionCooldown {
            let rem = Int(Config.frictionCooldown - sinceFriction)
            return "friction_cooldown(\(rem)s_left)"
        }

        // 版本防重：同一个 App 版本只请求一次
        let version = currentAppVersion
        if let lastVersion = lastPromptedVersion, !lastVersion.isEmpty, lastVersion == version {
            return "already_prompted_version(\(version))"
        }

        // 时间冷却：两次请求至少间隔 90 天
        if let lastPrompted = lastPromptedAt {
            let sincePrompt = now.timeIntervalSince(lastPrompted)
            if sincePrompt < Config.promptCooldown {
                let remDays = Int((Config.promptCooldown - sincePrompt) / 86400)
                return "prompt_cooldown(\(remDays)d_left)"
            }
        }

        // 新用户信任养成期：首次真实使用满 18h 且跨 ≥ 2 个活跃自然日
        guard let firstUse = firstPairedUseAt else {
            return "no_first_use_timestamp"
        }
        let ageSec = now.timeIntervalSince(firstUse)
        guard ageSec >= Config.minAgeSinceFirstUse else {
            return String(format: "age(%.1fh<18.0h)", ageSec / 3600)
        }
        guard activeDays.count >= Config.minActiveDays else {
            return "active_days(\(activeDays.count)<\(Config.minActiveDays))"
        }
        guard completedDelightLoops >= Config.minDelightLoops else {
            return "delight_loops(\(completedDelightLoops)<\(Config.minDelightLoops))"
        }
        guard delightScore >= Config.minDelightScore else {
            return "delight_score(\(delightScore)<\(Config.minDelightScore))"
        }

        return nil
    }

    private func meetsAllEligibilityCriteria() -> Bool {
        eligibilityBlocker() == nil
    }

    private func schedulePrompt(
        after delay: TimeInterval,
        reason: String,
        extraQuietCheck: (@MainActor () -> Bool)?
    ) {
        cancelScheduledPrompt()
        let clampedDelay = max(0.3, delay)
        scheduledPromptTask = Task { @MainActor [weak self] in
            let nanos = UInt64(clampedDelay * 1_000_000_000)
            try? await Task.sleep(nanoseconds: nanos)
            guard !Task.isCancelled, let self else { return }
            self.scheduledPromptTask = nil
            self.attemptPresentReviewIfQuiet(reason: reason, extraQuietCheck: extraQuietCheck)
        }
    }

    private func attemptPresentReviewIfQuiet(
        reason: String,
        extraQuietCheck: (@MainActor () -> Bool)?
    ) {
        if let blocker = eligibilityBlocker() {
            debugLog("attemptPresent(\(reason)) skipped -> \(blocker)")
            return
        }
        guard UIApplication.shared.applicationState == .active else {
            debugLog("attemptPresent(\(reason)) skipped -> app_not_active")
            return
        }
        guard !isKeyboardVisible else {
            debugLog("attemptPresent(\(reason)) skipped -> keyboard_visible")
            return
        }
        guard !VoiceCallManager.shared.isInCall else {
            debugLog("attemptPresent(\(reason)) skipped -> in_voice_call")
            return
        }
        guard !AudioRecorderManager.shared.isRecording else {
            debugLog("attemptPresent(\(reason)) skipped -> recording_audio")
            return
        }
        guard !PushNotificationManager.shared.hasBlockingModalPresented else {
            debugLog("attemptPresent(\(reason)) skipped -> blocking_modal_flag")
            return
        }
        if let extraQuietCheck, !extraQuietCheck() {
            debugLog("attemptPresent(\(reason)) skipped -> extra_quiet_check_false")
            return
        }

        guard let scene = activeWindowScene(), !hasPresentedModal(in: scene) else {
            debugLog("attemptPresent(\(reason)) skipped -> no_scene_or_modal_presented")
            return
        }

        // 真正触发系统原生评分弹窗并记录频控状态
        pendingMoment = nil
        clearBackgroundDelight()
        hasRequestedInCurrentLaunch = true
        defaults.set(Date().timeIntervalSince1970, forKey: Keys.lastPromptedAt)
        defaults.set(currentAppVersion, forKey: Keys.lastPromptedVersion)

        AppStore.requestReview(in: scene)
        debugLog("Requested native StoreKit review (reason: \(reason), score: \(delightScore), loops: \(completedDelightLoops), days: \(activeDays.count))")
    }

    private func activeWindowScene() -> UIWindowScene? {
        UIApplication.shared.connectedScenes
            .compactMap { $0 as? UIWindowScene }
            .first(where: { $0.activationState == .foregroundActive })
    }

    /// 检查当前活跃窗口是否存在任何盖在顶层的 Sheet / FullScreenCover / Alert / ShareSheet。
    private func hasPresentedModal(in scene: UIWindowScene) -> Bool {
        for window in scene.windows where !window.isHidden && window.alpha > 0.01 {
            if let root = window.rootViewController, root.presentedViewController != nil {
                return true
            }
        }
        return false
    }

    private func debugLog(_ message: String) {
        #if DEBUG
        print("[AppReviewManager] \(message)")
        #endif
    }
}
