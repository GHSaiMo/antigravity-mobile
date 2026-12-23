import SwiftUI
import QuartzCore
import UIKit

/// Zero-size UIKit bridge replacing `.onChange(of: totalUTF8)` on `PacedAgentRow`, so
/// rapid streaming length updates never register a SwiftUI `onChange(of: Int)` AttributeGraph
/// node that can fault under burst traffic or delayed UI frames.
private struct PacedAgentSyncBridge: UIViewRepresentable {
    let full: String
    let totalUTF8: Int
    let isActive: Bool
    let onGrowSync: (String, Int, Bool) -> Void

    final class ProbeView: UIView {
        var lastUTF8: Int = -1
        var wasActive = false
    }

    func makeUIView(context: Context) -> ProbeView {
        let view = ProbeView(frame: .zero)
        view.isHidden = true
        view.isUserInteractionEnabled = false
        return view
    }

    func updateUIView(_ uiView: ProbeView, context: Context) {
        let changed = uiView.lastUTF8 != totalUTF8 || uiView.wasActive != isActive
        let initial = uiView.lastUTF8 < 0
        uiView.lastUTF8 = totalUTF8
        uiView.wasActive = isActive
        if !initial && changed { onGrowSync(full, totalUTF8, isActive) }
    }
}

/// 对齐屏幕 VSync（60Hz）的时间驱动节拍器，替代不稳定的 `Task.sleep(33ms)`，
/// 按真实经过时间 `dt` 积分推进字符，避免 120Hz ProMotion 屏幕上的拍点漂移与顿挫。
@MainActor
final class PacedDisplayLinkDriver: NSObject {
    private final class WeakProxy: NSObject {
        weak var owner: PacedDisplayLinkDriver?
        init(_ owner: PacedDisplayLinkDriver) { self.owner = owner }
        @objc func handleFrame(_ link: CADisplayLink) {
            if let owner {
                MainActor.assumeIsolated {
                    owner.handleFrame(link)
                }
            } else {
                link.invalidate()
            }
        }
    }

    private var displayLink: CADisplayLink?
    private var lastTimestamp: CFTimeInterval = 0
    var latestContent: String = ""
    var targetUTF8: Int = 0
    var byteCarry: Double = 0
    var isSnapScheduled: Bool = false
    var isDisappeared: Bool = false
    var wasStreaming = false
    var latestIsActive = false
    var freezeObserverId: UUID? = nil
    weak var observedFreezeCoordinator: ChatGestureFreezeCoordinator? = nil
    var onTick: ((Double) -> Void)?

    deinit {
        displayLink?.invalidate()
        if let coordinator = observedFreezeCoordinator, let id = freezeObserverId {
            Task { @MainActor in
                coordinator.unregister(id)
            }
        }
    }

    func ensureGestureFreezeObserved(
        on coordinator: ChatGestureFreezeCoordinator,
        onChange: @escaping @MainActor (Bool) -> Void
    ) {
        if observedFreezeCoordinator === coordinator, freezeObserverId != nil {
            return
        }
        detachGestureFreezeObserver()
        observedFreezeCoordinator = coordinator
        freezeObserverId = coordinator.register(onChange)
    }

    func detachGestureFreezeObserver() {
        if let id = freezeObserverId {
            observedFreezeCoordinator?.unregister(id)
        }
        freezeObserverId = nil
        observedFreezeCoordinator = nil
    }

    var isRunning: Bool {
        displayLink != nil
    }

    func start() {
        guard displayLink == nil else { return }
        let proxy = WeakProxy(self)
        let link = CADisplayLink(target: proxy, selector: #selector(WeakProxy.handleFrame(_:)))
        if #available(iOS 15.0, *) {
            // 60Hz 文字步进配合 120Hz 平滑滚屏：在视觉丝滑与 SwiftUI diff 开销间取得最佳平衡
            link.preferredFrameRateRange = CAFrameRateRange(minimum: 30, maximum: 60, preferred: 60)
        }
        lastTimestamp = 0
        link.add(to: .main, forMode: .common)
        displayLink = link
    }

    func stop() {
        displayLink?.invalidate()
        displayLink = nil
        onTick = nil
        byteCarry = 0
        lastTimestamp = 0
    }

    private func handleFrame(_ link: CADisplayLink) {
        let dt: Double
        if lastTimestamp > 0 {
            dt = min(max(link.timestamp - lastTimestamp, 1.0 / 120.0), 1.0 / 20.0)
        } else {
            dt = 1.0 / 60.0
        }
        lastTimestamp = link.timestamp
        onTick?(dt)
    }
}

/// 流式输出的“匀速播放”：网关推送的文本增量可能一次来很多（网络好时一帧几百字），
/// 直接渲染会让内容疯狂上涨、自动跟随滚动飞快，什么都看不清。
/// 这里把 Agent 消息文本的显示进度和网络到达速度解耦，按对齐 VSync 的时间积分速率逐步追上目标文本：
/// 1. 内部按 O(1) UTF-8 偏移推进并自动对齐到完整 Unicode 字素与已到达的 Markdown 链接/行首标记边界，
///    绝不把已经到齐的 `[文件名](file:///...)` 故意切碎成 20 帧撑高又坍缩；
/// 2. 当外层已挂载 `ChatScrollBottomPinner` 时，滚动跟随由 120Hz `CADisplayLink` 亚像素平滑单向追底完成。
struct PacedAgentRow<Content: View>: View {
    let message: ChatMessage
    let isActive: Bool
    let scrollHUD: ChatScrollHUDState
    /// 每次显示长度增长后的兜底回调（仅当无法挂接底层 UIScrollView 时触发）。
    let onGrow: () -> Void
    @ViewBuilder let content: (ChatMessage, Bool) -> Content

    @State private var shownUTF8: Int = -1
    @State private var driver = PacedDisplayLinkDriver()
    @State private var resumeTick: UInt64 = 0

    /// 积压追平时间常数（秒）：越大越平缓；配合上下限速度曲线消除 250ms 网络分包导致的忽快忽慢。
    private static var catchUpHorizonSeconds: Double { 0.44 }
    private static var minBytesPerSecond: Double { 78.0 }
    private static var maxBytesPerSecond: Double { 1600.0 }

    var body: some View {
        let _ = resumeTick
        let full = message.content
        let totalUTF8 = full.utf8.count
        let gestureActive = scrollHUD.gestureFreeze.isActive
        let streaming = gestureActive && shownUTF8 >= 0 ? driver.wasStreaming : isActive
        let isPacing = streaming && shownUTF8 >= 0 && shownUTF8 < totalUTF8
        let visible: ChatMessage = {
            guard isPacing else { return message }
            let endIdx = Self.clampedCharacterIndex(utf8Offset: shownUTF8, in: full)
            return message.withContent(String(full[..<endIdx]))
        }()
        content(visible, streaming)
            .onAppear { sync(full: full, totalUTF8: totalUTF8, isActive: isActive, initial: true) }
            .background(
                PacedAgentSyncBridge(full: full, totalUTF8: totalUTF8, isActive: isActive) { newFull, newTotal, newActive in
                    sync(full: newFull, totalUTF8: newTotal, isActive: newActive, initial: false)
                }
                .allowsHitTesting(false)
                .accessibilityHidden(true)
            )
            .onDisappear {
                driver.isDisappeared = true
                driver.isSnapScheduled = false
                driver.detachGestureFreezeObserver()
                driver.stop()
                driver.latestContent = ""
                driver.targetUTF8 = 0
                driver.latestIsActive = false
                if shownUTF8 != -1 {
                    DispatchQueue.main.async {
                        if driver.isDisappeared && shownUTF8 != -1 {
                            shownUTF8 = -1
                        }
                    }
                }
            }
    }

    private func scheduleSnapShownToTarget() {
        guard !driver.isSnapScheduled else { return }
        driver.isSnapScheduled = true
        // Coalesce @State `shownUTF8` resets onto the next main runloop turn so high-frequency
        // `.onChange(of: totalUTF8)` updates never mutate `@State` synchronously inside SwiftUI's
        // AttributeGraph pass and trigger `onChange(of: Int) action tried to update multiple times per frame`.
        DispatchQueue.main.async {
            driver.isSnapScheduled = false
            guard !driver.isDisappeared else { return }
            let target = driver.targetUTF8
            if shownUTF8 != target {
                shownUTF8 = target
            }
        }
    }

    private func sync(full: String, totalUTF8: Int, isActive: Bool, initial: Bool) {
        driver.isDisappeared = false
        driver.latestContent = full
        driver.targetUTF8 = totalUTF8
        driver.latestIsActive = isActive
        let gestureActive = scrollHUD.gestureFreeze.isActive
        let needsGestureObserver = isActive || (shownUTF8 >= 0 && shownUTF8 < totalUTF8) || (gestureActive && !initial && shownUTF8 >= 0)
        if needsGestureObserver {
            driver.ensureGestureFreezeObserved(on: scrollHUD.gestureFreeze) { active in
                guard !driver.isDisappeared else { return }
                if active {
                    driver.stop()
                } else {
                    let streamingChanged = driver.wasStreaming != driver.latestIsActive
                    sync(full: driver.latestContent, totalUTF8: driver.targetUTF8, isActive: driver.latestIsActive, initial: false)
                    if streamingChanged {
                        resumeTick &+= 1
                    }
                }
            }
        } else {
            driver.detachGestureFreezeObserver()
        }
        // The message slice is frozen while panning. Also pause bytes already
        // queued on the display link, then resume at the same prefix on idle.
        if gestureActive && !initial && shownUTF8 >= 0 {
            driver.stop()
            return
        }
        driver.wasStreaming = isActive
        // History corrections and cache -> live snapshots are complete replacements.
        // Only the active streaming reply owns the display link and scroll pacing.
        if !isActive {
            driver.stop()
            if shownUTF8 != totalUTF8 { scheduleSnapShownToTarget() }
            return
        }
        if initial || shownUTF8 < 0 {
            // 首次出现（含历史加载、列表回收后重现）直接显示完整内容，只对之后的增长做节奏控制。
            // 注意：`shownUTF8 < 0` 时 `isPacing` 已为 false，首帧直接渲染全文，无需同帧同步写 `@State`。
            if shownUTF8 != totalUTF8 {
                scheduleSnapShownToTarget()
            }
            driver.byteCarry = 0
            return
        }
        if totalUTF8 < shownUTF8 {
            scheduleSnapShownToTarget()
            driver.byteCarry = 0
            return
        }
        guard shownUTF8 < totalUTF8 else { return }
        guard !driver.isRunning else { return }

        scrollHUD.activePacer = driver
        driver.onTick = { dt in
            let currentFull = driver.latestContent
            let liveTarget = currentFull.utf8.count
            driver.targetUTF8 = liveTarget
            let backlog = liveTarget - shownUTF8
            if backlog <= 0 {
                driver.stop()
                return
            }

            let bytesPerSec = min(
                max(Double(backlog) / Self.catchUpHorizonSeconds, Self.minBytesPerSecond),
                Self.maxBytesPerSecond
            )
            driver.byteCarry += bytesPerSec * dt
            let stepBytes = Int(driver.byteCarry.rounded(.down))
            // 至少推进 3 字节（约 1 个完整中文字符），避免半字符原地空转
            guard stepBytes >= 3 || backlog <= 3 else { return }
            driver.byteCarry = max(0, driver.byteCarry - Double(stepBytes))

            let effectiveStep = min(max(stepBytes, 3), backlog)
            let rawNext = min(shownUTF8 + effectiveStep, liveTarget)
            let snappedNext = Self.snapForwardPastCompleteSyntax(utf8Offset: rawNext, in: currentFull)
            let finalNext = min(snappedNext, liveTarget)
            if finalNext > shownUTF8 {
                shownUTF8 = finalNext
                if scrollHUD.underlyingScrollView == nil {
                    onGrow()
                }
            }
            if shownUTF8 >= liveTarget {
                driver.stop()
            }
        }
        driver.start()
    }

    /// O(1) 将 UTF-8 偏移对齐到不截断多字节字符与组合字素（如 Emoji ZWJ）的安全 `String.Index`。
    static func clampedCharacterIndex(utf8Offset: Int, in text: String) -> String.Index {
        let utf8 = text.utf8
        guard utf8Offset < utf8.count else { return text.endIndex }
        guard utf8Offset > 0 else { return text.startIndex }
        var idx = utf8.index(utf8.startIndex, offsetBy: utf8Offset)
        while idx < text.endIndex && idx.samePosition(in: text) == nil {
            idx = utf8.index(after: idx)
        }
        if idx < text.endIndex {
            let range = text.rangeOfComposedCharacterSequence(at: idx)
            if range.lowerBound < idx {
                idx = range.upperBound
            }
        }
        return idx
    }

    /// 若推进落点刚好切在“全文里已经完整到达”的 Markdown 链接 `[label](url)`、
    /// 行首块级标记（`## ` / `- ` / `1. `）或管道表格行 `| ... |` 中间，则顺势对齐到该语法闭合处，
    /// 避免人为制造多帧半截原始 URL 撑高再坍缩。
    static func snapForwardPastCompleteSyntax(utf8Offset: Int, in text: String) -> Int {
        let total = text.utf8.count
        guard utf8Offset > 0, utf8Offset < total else { return utf8Offset }

        let idx = clampedCharacterIndex(utf8Offset: utf8Offset, in: text)
        guard idx < text.endIndex else { return total }

        let lineStart: String.Index = {
            if let nl = text[..<idx].lastIndex(of: "\n") {
                return text.index(after: nl)
            }
            return text.startIndex
        }()
        let lineEnd = text[idx...].firstIndex(of: "\n") ?? text.endIndex

        // 1. 落点位于已闭合的 Markdown 链接 `](...)` URL 内部：直接跳过到 `)` 后
        if let linkClose = findEnclosingClosedLinkEnd(at: idx, lineStart: lineStart, lineEnd: lineEnd, in: text) {
            return text.utf8.distance(from: text.startIndex, to: linkClose)
        }

        // 2. 落点位于完整管道表格行 `| ... |` 中间（且该行在全文中已闭合 `|`）：整行一步到位
        let fullLineTrimmed = text[lineStart..<lineEnd].trimmingCharacters(in: .whitespaces)
        if fullLineTrimmed.hasPrefix("|") && fullLineTrimmed.hasSuffix("|") && fullLineTrimmed.count >= 3 {
            return text.utf8.distance(from: text.startIndex, to: lineEnd)
        }

        // 3. 落点刚好停在行首块标记（`#`/`##`/`-`/`*`/`+`/`>`/`1.`）而后续正文已到达：跳过标记和空格
        let prefixOnLine = text[lineStart..<idx].trimmingCharacters(in: .whitespaces)
        if isIncompleteLeadingBlockMarker(prefixOnLine) {
            var cursor = idx
            while cursor < lineEnd && (text[cursor] == "#" || text[cursor] == " " || text[cursor] == "." || text[cursor] == ")") {
                cursor = text.index(after: cursor)
            }
            if cursor < lineEnd {
                cursor = text.index(after: cursor)
            }
            return text.utf8.distance(from: text.startIndex, to: cursor)
        }

        return text.utf8.distance(from: text.startIndex, to: idx)
    }

    private static func findEnclosingClosedLinkEnd(
        at idx: String.Index,
        lineStart: String.Index,
        lineEnd: String.Index,
        in text: String
    ) -> String.Index? {
        let before = text[lineStart..<idx]
        guard let openRange = before.range(of: "](", options: .backwards) else { return nil }
        let destStart = openRange.upperBound
        // 检查从 `](` 到当前落点之间是否还没闭合 `)`
        var depth = 1
        var cursor = destStart
        while cursor < idx {
            let ch = text[cursor]
            if ch == "(" { depth += 1 }
            else if ch == ")" {
                depth -= 1
                if depth == 0 { return nil }
            }
            cursor = text.index(after: cursor)
        }
        // 继续向后查找同行内已到达的闭合 `)`（限长 512 字符防止误吞超长括号文本）
        var scanned = 0
        while cursor < lineEnd && scanned < 512 {
            let ch = text[cursor]
            if ch == "(" { depth += 1 }
            else if ch == ")" {
                depth -= 1
                if depth == 0 {
                    return text.index(after: cursor)
                }
            }
            cursor = text.index(after: cursor)
            scanned += 1
        }
        return nil
    }

    private static func isIncompleteLeadingBlockMarker(_ trimmed: String) -> Bool {
        guard !trimmed.isEmpty, trimmed.count <= 8 else { return false }
        if trimmed == "-" || trimmed == "*" || trimmed == "+" || trimmed == ">" || trimmed == "•" {
            return true
        }
        if trimmed.allSatisfy({ $0 == "#" }) && trimmed.count <= 6 {
            return true
        }
        if (trimmed.hasSuffix(".") || trimmed.hasSuffix(")")) && trimmed.count >= 2 {
            let digits = trimmed.dropLast()
            return !digits.isEmpty && digits.allSatisfy({ $0.isASCII && $0.isNumber })
        }
        return false
    }
}

extension ChatMessage {
    func withContent(_ text: String) -> ChatMessage {
        ChatMessage(
            id: id,
            sender: sender,
            content: text,
            thinking: thinking,
            toolCount: toolCount,
            toolNames: toolNames,
            imageDataList: imageDataList,
            imageUrls: imageUrls,
            artifacts: artifacts,
            stepIndex: stepIndex,
            attemptCount: attemptCount,
            maxAttempts: maxAttempts,
            model: model,
            modelName: modelName,
            subagent: subagent,
            workflow: workflow,
            stepPlan: stepPlan,
            answeredQuestion: answeredQuestion,
            focusText: focusText,
            startedAt: startedAt,
            timestamp: timestamp,
            durationMs: durationMs,
            slashCommands: slashCommands,
            quotes: quotes,
            clientMessageId: clientMessageId,
            errorKind: errorKind,
            isOverflow: isOverflow,
            thinkingDuration: thinkingDuration,
            thinkingBlocks: thinkingBlocks,
            toolDetails: toolDetails,
            isScheduledTask: isScheduledTask,
            voiceChat: voiceChat
        )
    }
}
