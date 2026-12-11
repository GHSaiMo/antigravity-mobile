import SwiftUI

// MARK: - Below-Header Clipped Accordion Reveal Container

/// Clips expandable accordion content strictly below its header using an animatable
/// height-reveal `Layout` (avoiding SwiftUI `VStack` conditional-removal drift over
/// or above the header row), while keeping collapsed content lazily unmounted.
private struct AccordionRevealLayout: Layout {
    var progress: CGFloat

    var animatableData: CGFloat {
        get { progress }
        set { progress = newValue }
    }

    func sizeThatFits(
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) -> CGSize {
        let clamped = min(max(progress, 0), 1)
        guard let subview = subviews.first else {
            return CGSize(width: proposal.width ?? 0, height: 0)
        }
        if clamped <= 0.0001, let width = proposal.width {
            return CGSize(width: width, height: 0)
        }
        let ideal = subview.sizeThatFits(
            ProposedViewSize(width: proposal.width, height: nil)
        )
        return CGSize(
            width: proposal.width ?? ideal.width,
            height: ideal.height * clamped
        )
    }

    func placeSubviews(
        in bounds: CGRect,
        proposal: ProposedViewSize,
        subviews: Subviews,
        cache: inout ()
    ) {
        guard let subview = subviews.first else { return }
        subview.place(
            at: CGPoint(x: bounds.minX, y: bounds.minY),
            anchor: .topLeading,
            proposal: ProposedViewSize(width: bounds.width, height: nil)
        )
    }
}

struct AccordionRevealContainer<Content: View>: View {
    let isExpanded: Bool
    let topSpacing: CGFloat
    let animation: Animation
    @ViewBuilder let content: () -> Content

    @State private var isMounted: Bool
    @State private var revealProgress: CGFloat
    @State private var transitionGen: Int = 0
    @State private var pendingRevealWork: DispatchWorkItem? = nil
    @State private var unmountTask: Task<Void, Never>? = nil

    init(
        isExpanded: Bool,
        topSpacing: CGFloat = 0,
        animation: Animation = .spring(response: 0.26, dampingFraction: 1.0),
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.isExpanded = isExpanded
        self.topSpacing = topSpacing
        self.animation = animation
        self.content = content
        self._isMounted = State(initialValue: isExpanded)
        self._revealProgress = State(initialValue: isExpanded ? 1 : 0)
    }

    var body: some View {
        Group {
            if isMounted {
                AccordionRevealLayout(progress: revealProgress) {
                    content()
                        .padding(.top, topSpacing)
                        .frame(maxWidth: .infinity, alignment: .topLeading)
                }
                .opacity(Double(min(max(revealProgress * 1.35, 0), 1)))
                .clipped()
                .allowsHitTesting(isExpanded)
            }
        }
        .onAppear {
            guard transitionGen == 0 else { return }
            var tx = Transaction()
            tx.disablesAnimations = true
            withTransaction(tx) {
                if isExpanded {
                    if !isMounted { isMounted = true }
                    if revealProgress != 1 { revealProgress = 1 }
                } else {
                    if revealProgress != 0 { revealProgress = 0 }
                    if isMounted { isMounted = false }
                }
            }
        }
        .mgyOnChange(of: isExpanded) { _, expanded in
            transitionGen &+= 1
            let gen = transitionGen
            pendingRevealWork?.cancel()
            pendingRevealWork = nil
            unmountTask?.cancel()
            unmountTask = nil

            if expanded {
                if !isMounted {
                    var tx = Transaction()
                    tx.disablesAnimations = true
                    withTransaction(tx) {
                        isMounted = true
                        revealProgress = 0
                    }
                    let work = DispatchWorkItem {
                        guard gen == transitionGen else { return }
                        withAnimation(animation) {
                            revealProgress = 1
                        }
                    }
                    pendingRevealWork = work
                    DispatchQueue.main.async(execute: work)
                } else {
                    withAnimation(animation) {
                        revealProgress = 1
                    }
                }
            } else {
                withAnimation(animation) {
                    revealProgress = 0
                }
                unmountTask = Task { @MainActor in
                    try? await Task.sleep(nanoseconds: 340_000_000)
                    guard !Task.isCancelled, gen == transitionGen else { return }
                    var tx = Transaction()
                    tx.disablesAnimations = true
                    withTransaction(tx) {
                        isMounted = false
                    }
                }
            }
        }
        .onDisappear {
            pendingRevealWork?.cancel()
            pendingRevealWork = nil
            unmountTask?.cancel()
            unmountTask = nil
        }
    }
}

// MARK: - 2×2 Pulsing 4-Dot Spinner (Matches Desktop Antigravity `$vc`)

public struct StepPlanDotSpinner: View {
    public var size: CGFloat = 15
    private let dotOffsets: [Double] = [0.0, 0.2, 0.4, 0.6]
    private let period: Double = 1.4

    public init(size: CGFloat = 15) {
        self.size = size
    }

    public var body: some View {
        let dotSize = max(3.0, (size / 4.0).rounded())
        let gap = max(2.0, (size / 7.5).rounded())
        TimelineView(.animation(minimumInterval: 1.0 / 15.0)) { context in
            let t = context.date.timeIntervalSinceReferenceDate
            VStack(spacing: gap) {
                HStack(spacing: gap) {
                    dotView(time: t, offset: dotOffsets[0], dotSize: dotSize)
                    dotView(time: t, offset: dotOffsets[1], dotSize: dotSize)
                }
                HStack(spacing: gap) {
                    dotView(time: t, offset: dotOffsets[2], dotSize: dotSize)
                    dotView(time: t, offset: dotOffsets[3], dotSize: dotSize)
                }
            }
            .frame(width: size, height: size)
        }
    }

    private func dotView(time: TimeInterval, offset: Double, dotSize: CGFloat) -> some View {
        let phase = ((time - offset).truncatingRemainder(dividingBy: period) + period)
            .truncatingRemainder(dividingBy: period) / period
        // Smooth ease-in-out pulse matching CSS agentStateDot
        let wave = 0.5 - 0.5 * cos(phase * 2.0 * .pi)
        let alpha = 0.26 + 0.62 * wave
        return Circle()
            .fill(Color.primary.opacity(alpha))
            .frame(width: dotSize, height: dotSize)
    }
}

// MARK: - Compact Circular Progress Ring (Matches Desktop Antigravity `lSc`)

public struct StepPlanProgressRing: View {
    public let done: Int
    public let total: Int
    public var size: CGFloat = 13

    public init(done: Int, total: Int, size: CGFloat = 13) {
        self.done = done
        self.total = total
        self.size = size
    }

    private var ratio: CGFloat {
        guard total > 0 else { return 0 }
        return min(1, max(0, CGFloat(done) / CGFloat(total)))
    }

    public var body: some View {
        ZStack {
            Circle()
                .stroke(Color.secondary.opacity(0.25), lineWidth: 1.8)
            Circle()
                .trim(from: 0, to: ratio)
                .stroke(
                    Color.secondary,
                    style: StrokeStyle(lineWidth: 1.8, lineCap: .round)
                )
                .rotationEffect(.degrees(-90))
        }
        .frame(width: size, height: size)
    }
}

// MARK: - Answered Ask-Question Card (Desktop Antigravity Parity)

public struct AnsweredQuestionCardView: View {
    public let card: AnsweredQuestionItem

    public init(card: AnsweredQuestionItem) {
        self.card = card
    }

    private var headerTitle: String {
        if card.items.count == 1 {
            return String(localized: "1 个问题")
        }
        return String(localized: "\(card.items.count) 个问题", locale: AppUILanguage.westernDigitLocale)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 6) {
                Image(systemName: "questionmark.square")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(.secondary)
                Text(headerTitle)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(.secondary)
                Spacer(minLength: 0)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 9)

            Divider()
                .overlay(Color.primary.opacity(0.08))

            VStack(alignment: .leading, spacing: 10) {
                ForEach(Array(card.items.enumerated()), id: \.offset) { idx, entry in
                    if idx > 0 {
                        Divider()
                            .overlay(Color.primary.opacity(0.06))
                    }
                    VStack(alignment: .leading, spacing: 5) {
                        if !entry.question.isEmpty {
                            Text(entry.question)
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundStyle(.primary)
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                        }
                        ForEach(Array(entry.answers.enumerated()), id: \.offset) { _, ans in
                            Text(ans)
                                .font(.system(size: 13, weight: .regular))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                        }
                        if !entry.writeIn.isEmpty {
                            Text(entry.writeIn)
                                .font(.system(size: 13, weight: .regular))
                                .foregroundStyle(.secondary)
                                .fixedSize(horizontal: false, vertical: true)
                                .textSelection(.enabled)
                        }
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 11)
        }
        .background(Color(uiColor: .secondarySystemBackground).opacity(0.75))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.9)
        )
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - Step Plan Card & Collapsed Progress Chip (Scheme A: 1:1 Desktop Parity)

private struct StepPlanCascadeIdEnvironmentKey: EnvironmentKey {
    static let defaultValue: String = ""
}

extension EnvironmentValues {
    var stepPlanCascadeId: String {
        get { self[StepPlanCascadeIdEnvironmentKey.self] }
        set { self[StepPlanCascadeIdEnvironmentKey.self] = newValue }
    }
}

@MainActor
private enum StepPlanCollapseMemory {
    private static let storageKey = "mgy.collapsedStepPlanKeys.v1"
    private static let maxStoredKeys = 200
    private static var loaded = false
    private static var orderedKeys: [String] = []
    private static var keySet: Set<String> = []

    private static func ensureLoaded() {
        guard !loaded else { return }
        loaded = true
        let saved = UserDefaults.standard.stringArray(forKey: storageKey) ?? []
        orderedKeys = saved
        keySet = Set(saved)
    }

    static func key(cascadeId: String, anchorStepIndex: Int, scrollAnchorID: String?) -> String {
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        if !cid.isEmpty {
            return "\(cid)#\(anchorStepIndex)"
        }
        return "\(scrollAnchorID ?? "plan")#\(anchorStepIndex)"
    }

    static func isCollapsed(_ key: String) -> Bool {
        ensureLoaded()
        return keySet.contains(key)
    }

    static func setCollapsed(_ collapsed: Bool, for key: String) {
        ensureLoaded()
        if collapsed {
            if !keySet.contains(key) {
                orderedKeys.append(key)
                keySet.insert(key)
                if orderedKeys.count > maxStoredKeys {
                    let overflow = orderedKeys.count - maxStoredKeys
                    let dropped = Array(orderedKeys.prefix(overflow))
                    orderedKeys.removeFirst(overflow)
                    for d in dropped { keySet.remove(d) }
                }
                UserDefaults.standard.set(orderedKeys, forKey: storageKey)
            }
        } else {
            if keySet.remove(key) != nil {
                orderedKeys.removeAll(where: { $0 == key })
                UserDefaults.standard.set(orderedKeys, forKey: storageKey)
            }
        }
    }
}

public struct StepPlanCardView: View {
    @Environment(\.stepPlanCascadeId) private var cascadeId
    public let plan: StepPlanItem
    /// True when this is the LAST step_plan in the conversation (defaults to expanded on entry
    /// unless the user previously explicitly collapsed this specific plan card).
    public let isActivePlan: Bool
    public var scrollAnchorID: String? = nil
    @State private var isManuallyExpanded: Bool = false
    @State private var isManuallyCollapsedWhenActive: Bool = false
    @State private var didHydrateCollapseMemory: Bool = false
    @State private var translatedTitles: [String: String] = [:]
    @ObservedObject private var aiAssist = AIAssistManager.shared

    public init(plan: StepPlanItem, isActivePlan: Bool, scrollAnchorID: String? = nil) {
        self.plan = plan
        self.isActivePlan = isActivePlan
        self.scrollAnchorID = scrollAnchorID
    }

    private var memoryKey: String {
        StepPlanCollapseMemory.key(
            cascadeId: cascadeId,
            anchorStepIndex: plan.anchorStepIndex,
            scrollAnchorID: scrollAnchorID
        )
    }

    private var hasInProgressStep: Bool {
        plan.items.contains { $0.status == "in_progress" }
    }

    private func resolvedTitle(for item: StepPlanItemEntry) -> String {
        guard AIAssistManager.shared.isLiveStatusTranslateActive else { return item.title }
        if let tr = translatedTitles[item.key] ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "step_plan", text: item.title) {
            return tr
        }
        return item.title
    }

    private var chipLabel: String {
        var parts: [String] = []
        if plan.totalCount > 0 {
            parts.append(String(localized: "\(plan.doneCount)/\(plan.totalCount) 步", locale: AppUILanguage.westernDigitLocale))
        }
        if plan.failedCount > 0 {
            parts.append(String(localized: "\(plan.failedCount) 失败", locale: AppUILanguage.westernDigitLocale))
        }
        if plan.skippedCount > 0 {
            parts.append(String(localized: "\(plan.skippedCount) 跳过", locale: AppUILanguage.westernDigitLocale))
        }
        return parts.joined(separator: " · ")
    }

    private var isCardExpanded: Bool {
        if isActivePlan {
            if !didHydrateCollapseMemory {
                return !StepPlanCollapseMemory.isCollapsed(memoryKey)
            }
            return !isManuallyCollapsedWhenActive
        }
        return isManuallyExpanded
    }

    private var stickyTitle: String {
        if let active = plan.items.first(where: { $0.status == "in_progress" }) {
            let title = resolvedTitle(for: active)
            if !title.isEmpty {
                return "\(chipLabel) · \(title)"
            }
        }
        return chipLabel
    }

    private func togglePlanExpanded() {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        withAnimation(.spring(response: 0.28, dampingFraction: 1.0)) {
            if isActivePlan {
                let nextCollapsed = isCardExpanded
                didHydrateCollapseMemory = true
                isManuallyCollapsedWhenActive = nextCollapsed
                StepPlanCollapseMemory.setCollapsed(nextCollapsed, for: memoryKey)
            } else {
                isManuallyExpanded.toggle()
            }
        }
    }

    public var body: some View {
        let expanded = isCardExpanded
        let showRunningSpinner = isActivePlan && hasInProgressStep
        VStack(alignment: .leading, spacing: 0) {
            Button(action: togglePlanExpanded) {
                HStack(spacing: 6) {
                    if showRunningSpinner {
                        StepPlanDotSpinner(size: 13)
                    } else {
                        StepPlanProgressRing(done: plan.doneCount, total: plan.totalCount)
                    }
                    Text(chipLabel)
                        .font(.system(size: 12.5, weight: .medium).monospacedDigit())
                        .foregroundColor(expanded ? .primary : .secondary)
                    AccordionChevronImage(isExpanded: expanded, size: 9.5, weight: .semibold)
                        .foregroundColor(.secondary.opacity(0.7))
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 5.5)
                .background(Color(uiColor: .tertiarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .strokeBorder(Color.primary.opacity(0.08), lineWidth: 0.7)
                )
            }
            .buttonStyle(.plain)
            .zIndex(2)

            AccordionRevealContainer(isExpanded: expanded, topSpacing: 6) {
                checklistCard(isRunning: showRunningSpinner)
            }
            .zIndex(1)
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .chatStickyCollapsible(
            id: "step-plan-\(plan.anchorStepIndex)-\(scrollAnchorID ?? "inline")",
            title: stickyTitle,
            scrollAnchorID: scrollAnchorID,
            depth: 0,
            isExpanded: expanded
        ) {
            withAnimation(.spring(response: 0.26, dampingFraction: 1.0)) {
                if isActivePlan {
                    didHydrateCollapseMemory = true
                    isManuallyCollapsedWhenActive = true
                    StepPlanCollapseMemory.setCollapsed(true, for: memoryKey)
                } else {
                    isManuallyExpanded = false
                }
            }
        }
        .onAppear {
            if isActivePlan && !didHydrateCollapseMemory {
                isManuallyCollapsedWhenActive = StepPlanCollapseMemory.isCollapsed(memoryKey)
                didHydrateCollapseMemory = true
            }
        }
        .mgyOnChange(of: cascadeId) { _, _ in
            if isActivePlan {
                isManuallyCollapsedWhenActive = StepPlanCollapseMemory.isCollapsed(memoryKey)
                didHydrateCollapseMemory = true
            }
        }
        .mgyOnChange(of: isActivePlan) { wasActive, nowActive in
            if wasActive && !nowActive {
                withAnimation(.easeInOut(duration: 0.22)) {
                    isManuallyExpanded = false
                }
            } else if !wasActive && nowActive {
                isManuallyCollapsedWhenActive = StepPlanCollapseMemory.isCollapsed(memoryKey)
                didHydrateCollapseMemory = true
            }
        }
        .task(id: "\(plan.anchorStepIndex)|\(isActivePlan)|\(expanded)|\(plan.items.map(\.title).joined(separator: "\u{1F}"))|\(AIAssistManager.shared.isLiveStatusTranslateActive)") {
            guard expanded else { return }
            let assist = AIAssistManager.shared
            guard assist.isLiveStatusTranslateActive else { return }
            let reqItems: [(id: String, kind: String, text: String)] = plan.items.compactMap { item in
                guard AIAssistManager.needsStepDetailTranslation(item.title) else { return nil }
                return (id: item.key, kind: "step_plan", text: item.title)
            }
            guard !reqItems.isEmpty else { return }
            let map = await assist.translateStepDetailsOnDemand(
                items: reqItems,
                sourceModule: "ios.step_plan",
                allowLiveStatusGate: true
            )
            if !map.isEmpty {
                for (k, v) in map {
                    translatedTitles[k] = v
                }
            }
        }
    }

    private func checklistCard(isRunning: Bool) -> some View {
        VStack(alignment: .leading, spacing: 9) {
            ForEach(plan.items) { item in
                HStack(alignment: .top, spacing: 10) {
                    statusIcon(for: item.status, isRunning: isRunning)
                        .frame(width: 16, height: 18, alignment: .center)

                    Text(resolvedTitle(for: item))
                        .font(.system(size: 13.5, weight: item.status == "in_progress" ? .medium : .regular))
                        .foregroundColor(titleColor(for: item.status))
                        .strikethrough(item.status == "skipped", color: .secondary)
                        .fixedSize(horizontal: false, vertical: true)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 11)
        .background(Color(uiColor: .secondarySystemBackground).opacity(0.75))
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .strokeBorder(Color.primary.opacity(0.10), lineWidth: 0.9)
        )
    }

    @ViewBuilder
    private func statusIcon(for status: String, isRunning: Bool) -> some View {
        switch status {
        case "done":
            Image(systemName: "checkmark.circle")
                .font(.system(size: 14.5, weight: .regular))
                .foregroundColor(.secondary)
        case "failed":
            Image(systemName: "exclamationmark.circle")
                .font(.system(size: 14.5, weight: .medium))
                .foregroundColor(.red)
        case "in_progress":
            if isRunning {
                StepPlanDotSpinner(size: 14)
            } else {
                Image(systemName: "pause.circle")
                    .font(.system(size: 14, weight: .regular))
                    .foregroundColor(.secondary)
            }
        case "skipped":
            Image(systemName: "circle.dashed")
                .font(.system(size: 14.5, weight: .regular))
                .foregroundColor(.secondary.opacity(0.6))
        default:
            Image(systemName: "circle")
                .font(.system(size: 14.5, weight: .regular))
                .foregroundColor(.secondary.opacity(0.75))
        }
    }

    private func titleColor(for status: String) -> Color {
        switch status {
        case "done", "skipped":
            return .secondary
        case "pending":
            return .primary.opacity(0.85)
        default:
            return .primary
        }
    }
}

// MARK: - Collapsible Thinking Process Block (Level-2 Disclosure inside Focus Row / Tool Batch)

public struct CollapsibleThinkingBlockView: View {
    public let thinking: String
    @State private var isExpanded: Bool

    public init(thinking: String, initiallyExpanded: Bool = false) {
        self.thinking = thinking
        self._isExpanded = State(initialValue: initiallyExpanded)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.spring(response: 0.28, dampingFraction: 1.0)) {
                    isExpanded.toggle()
                }
            } label: {
                HStack(spacing: 6) {
                    Label("思考过程", systemImage: "brain")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundColor(.indigo)

                    Spacer(minLength: 4)

                    AccordionChevronImage(isExpanded: isExpanded, size: 9.5, weight: .semibold)
                        .foregroundColor(.indigo.opacity(0.7))
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            AccordionRevealContainer(isExpanded: isExpanded) {
                MarkdownContentView(content: thinking)
                    .environment(\.markdownFontScaleMultiplier, 0.82)
                    .environment(\.markdownBlockSpacing, 6)
                    .foregroundStyle(.secondary)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 12)
                    .padding(.top, 2)
                    .padding(.bottom, 8)
            }
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .background(Color.indigo.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .strokeBorder(Color.indigo.opacity(0.14), lineWidth: 0.5)
        )
    }
}

// MARK: - Live Focus Status Row + Elapsed Timer (Matches Desktop Antigravity `tSc` + `rSc`)

public enum ElapsedTimerFormatter {
    private static let isoFractional: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoBasic: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    public static func parseDate(_ raw: String?) -> Date? {
        guard let trimmed = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !trimmed.isEmpty else {
            return nil
        }
        return isoFractional.date(from: trimmed) ?? isoBasic.date(from: trimmed)
    }

    public static func format(since start: Date, now: Date) -> String {
        let secs = max(0, Int(now.timeIntervalSince(start)))
        let h = secs / 3600
        let m = (secs % 3600) / 60
        let s = secs % 60
        switch AppUILanguage.current {
        case .zhHans:
            if h > 0 { return "\(h)时\(m)分\(s)秒" }
            if m > 0 { return "\(m)分\(s)秒" }
            return "\(s)秒"
        case .zhHant:
            if h > 0 { return "\(h)時\(m)分\(s)秒" }
            if m > 0 { return "\(m)分\(s)秒" }
            return "\(s)秒"
        case .ja:
            if h > 0 { return "\(h)時間\(m)分\(s)秒" }
            if m > 0 { return "\(m)分\(s)秒" }
            return "\(s)秒"
        case .en, .ptBR, .es, .de, .fr, .it, .pl, .ar, .he:
            if h > 0 { return "\(h)h \(m)m \(s)s" }
            if m > 0 { return "\(m)m \(s)s" }
            return "\(s)s"
        case .uk:
            if h > 0 { return "\(h)год \(m)хв \(s)с" }
            if m > 0 { return "\(m)хв \(s)с" }
            return "\(s)с"
        case .ms:
            if h > 0 { return "\(h)j \(m)m \(s)s" }
            if m > 0 { return "\(m)m \(s)s" }
            return "\(s)s"
        case .id:
            if h > 0 { return "\(h)j \(m)m \(s)dtk" }
            if m > 0 { return "\(m)m \(s)dtk" }
            return "\(s)dtk"
        case .th:
            if h > 0 { return "\(h)ชม. \(m)น. \(s)วิ" }
            if m > 0 { return "\(m)น. \(s)วิ" }
            return "\(s)วิ"
        case .ru:
            if h > 0 { return "\(h)ч \(m)м \(s)с" }
            if m > 0 { return "\(m)м \(s)с" }
            return "\(s)с"
        case .tr:
            if h > 0 { return "\(h)sa \(m)dk \(s)sn" }
            if m > 0 { return "\(m)dk \(s)sn" }
            return "\(s)sn"
        case .vi:
            if h > 0 { return "\(h)g \(m)p \(s)s" }
            if m > 0 { return "\(m)p \(s)s" }
            return "\(s)s"
        case .ko:
            if h > 0 { return "\(h)시간 \(m)분 \(s)초" }
            if m > 0 { return "\(m)분 \(s)초" }
            return "\(s)초"
        }
    }
}

// MARK: - Zero-Transaction Pulsing Opacity (Prevents SwiftUI `.animation(.repeatForever)` Position Flight)

/// Drives a smooth breathing opacity pulse using `TimelineView` without attaching an implicit
/// SwiftUI `Transaction` animation to the view. This prevents `.animation(.repeatForever, value:)`
/// from accidentally animating the view's layout `position`/`frame` when a `ScrollView` aligns on entry.
struct PulsingOpacityModifier: ViewModifier {
    let isActive: Bool
    let minOpacity: Double
    let period: Double
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    func body(content: Content) -> some View {
        if isActive && !reduceMotion {
            TimelineView(.animation(minimumInterval: 1.0 / 12.0)) { context in
                let t = context.date.timeIntervalSinceReferenceDate
                let phase = (t.truncatingRemainder(dividingBy: period) + period)
                    .truncatingRemainder(dividingBy: period) / period
                let wave = 0.5 + 0.5 * cos(phase * 2.0 * .pi)
                let alpha = minOpacity + (1.0 - minOpacity) * wave
                content.opacity(alpha)
            }
        } else {
            content
        }
    }
}

extension View {
    func pulsingOpacity(isActive: Bool, minOpacity: Double = 0.62, period: Double = 2.4) -> some View {
        modifier(PulsingOpacityModifier(isActive: isActive, minOpacity: minOpacity, period: period))
    }
}

public struct ActiveFocusToolRowView: View {
    public let focusText: String
    public let startedAt: String?
    public let thinking: String?
    public let thinkingDuration: String?
    public let thinkingBlocks: [ThinkingBlockItem]?
    public let toolDetails: [ToolDetailItem]?
    public let fallbackTools: [String]
    public let isExpandable: Bool
    public let scrollAnchorID: String?

    @State private var isExpanded: Bool = false

    public init(
        focusText: String,
        startedAt: String? = nil,
        thinking: String? = nil,
        thinkingDuration: String? = nil,
        thinkingBlocks: [ThinkingBlockItem]? = nil,
        toolDetails: [ToolDetailItem]? = nil,
        fallbackTools: [String] = [],
        isExpandable: Bool = true,
        scrollAnchorID: String? = nil
    ) {
        self.focusText = focusText
        self.startedAt = startedAt
        self.thinking = thinking
        self.thinkingDuration = thinkingDuration
        self.thinkingBlocks = thinkingBlocks
        self.toolDetails = toolDetails
        self.fallbackTools = fallbackTools
        self.isExpandable = isExpandable
        self.scrollAnchorID = scrollAnchorID
    }

    private var hasTools: Bool {
        !(toolDetails?.isEmpty ?? true) || !fallbackTools.isEmpty
    }

    private var hasDetails: Bool {
        let hasThinking = !(thinking?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true)
            || !(thinkingBlocks?.isEmpty ?? true)
        return isExpandable && (hasThinking || hasTools)
    }

    private var startDate: Date? {
        ElapsedTimerFormatter.parseDate(startedAt)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Group {
                if hasDetails {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        isExpanded.toggle()
                    } label: {
                        rowContent
                    }
                    .buttonStyle(.plain)
                } else {
                    rowContent
                }
            }
            .zIndex(2)

            AccordionRevealContainer(isExpanded: isExpanded && hasDetails, topSpacing: 4) {
                DesktopToolTimelineListView(
                    thinking: thinking,
                    thinkingDuration: thinkingDuration,
                    thinkingBlocks: thinkingBlocks,
                    toolDetails: toolDetails,
                    fallbackTools: fallbackTools,
                    isParentExpanded: isExpanded && hasDetails,
                    scrollAnchorID: scrollAnchorID
                )
            }
            .zIndex(1)
        }
        .frame(maxWidth: .infinity, alignment: .topLeading)
        .chatStickyCollapsible(
            id: "active-batch-\(scrollAnchorID ?? focusText)",
            title: focusText,
            scrollAnchorID: scrollAnchorID,
            depth: 0,
            isExpanded: isExpanded && hasDetails,
            onCollapse: {
                isExpanded = false
            }
        )
    }

    private var rowContent: some View {
        HStack(spacing: 6) {
            Text(focusText)
                .font(.system(size: 13, weight: .regular))
                .foregroundColor(.secondary)
                .pulsingOpacity(isActive: true, minOpacity: 0.62, period: 2.4)
                .lineLimit(1)
                .truncationMode(.tail)

            if let start = startDate {
                TimelineView(.periodic(from: .now, by: 1.0)) { context in
                    Text(ElapsedTimerFormatter.format(since: start, now: context.date))
                        .font(.system(size: 12.5, weight: .regular).monospacedDigit())
                        .foregroundColor(.secondary.opacity(0.85))
                        .fixedSize()
                }
            }

            if hasDetails {
                AccordionChevronImage(isExpanded: isExpanded, size: 10, weight: .medium)
                    .foregroundColor(.secondary.opacity(0.65))
                    .animation(.snappy(duration: 0.22, extraBounce: 0), value: isExpanded)
            }

            Spacer(minLength: 0)
        }
        .padding(.horizontal, 4)
        .padding(.vertical, 3)
        .contentShape(Rectangle())
    }
}
