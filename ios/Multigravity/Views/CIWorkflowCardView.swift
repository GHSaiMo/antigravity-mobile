import SwiftUI

// MARK: - GitHub Actions CI Run Models

public nonisolated struct CIStepItem: Codable, Identifiable, Hashable, Sendable {
    public var id: Int { number }
    public let number: Int
    public let name: String
    public let status: String
    public let conclusion: String?
    public let startedAt: String?
    public let completedAt: String?

    public init(
        number: Int,
        name: String,
        status: String,
        conclusion: String? = nil,
        startedAt: String? = nil,
        completedAt: String? = nil
    ) {
        self.number = number
        self.name = name
        self.status = status
        self.conclusion = conclusion
        self.startedAt = startedAt
        self.completedAt = completedAt
    }
}

public nonisolated struct CIJobItem: Codable, Identifiable, Hashable, Sendable {
    public let id: Int64
    public let name: String
    public let status: String
    public let conclusion: String?
    public let url: String?
    public let startedAt: String?
    public let completedAt: String?
    public let completedSteps: Int
    public let totalSteps: Int
    public let currentStep: String?
    public let steps: [CIStepItem]?

    public init(
        id: Int64,
        name: String,
        status: String,
        conclusion: String? = nil,
        url: String? = nil,
        startedAt: String? = nil,
        completedAt: String? = nil,
        completedSteps: Int = 0,
        totalSteps: Int = 0,
        currentStep: String? = nil,
        steps: [CIStepItem]? = nil
    ) {
        self.id = id
        self.name = name
        self.status = status
        self.conclusion = conclusion
        self.url = url
        self.startedAt = startedAt
        self.completedAt = completedAt
        self.completedSteps = completedSteps
        self.totalSteps = totalSteps
        self.currentStep = currentStep
        self.steps = steps
    }
}

public nonisolated struct CIRunItem: Codable, Identifiable, Hashable, Sendable {
    public var id: String { "\(normalizedHost)/\(owner.lowercased())/\(repo.lowercased())#\(runId)" }
    public var normalizedHost: String {
        let h = (host ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return h.isEmpty ? "github.com" : h
    }

    public let host: String?
    public let owner: String
    public let repo: String
    public let runId: Int64
    public let runAttempt: Int?
    public let workflowName: String
    public let displayTitle: String?
    public let event: String?
    public let headBranch: String
    public let headSha: String?
    public let url: String
    public let status: String
    public let conclusion: String?
    public let startedAt: String?
    public let updatedAt: String?
    public let primaryJobIndex: Int
    public let completedJobs: Int
    public let totalJobs: Int
    public let jobs: [CIJobItem]?
    public let watching: Bool
    public let autoWatchRepo: Bool?
    public let source: String?
    public let anchorMessageId: String?
    public let anchorStepIndex: Int?

    public var isActive: Bool {
        switch status.lowercased() {
        case "queued", "in_progress", "waiting", "requested", "pending":
            return true
        default:
            return false
        }
    }

    public var isFailed: Bool {
        let c = (conclusion ?? "").lowercased()
        return !isActive && (c == "failure" || c == "timed_out")
    }
}

public nonisolated struct GitHubActionsRunsResponse: Codable, Sendable {
    public let runs: [CIRunItem]?
}

public nonisolated struct GitHubActionsWatchResponse: Codable, Sendable {
    public let ok: Bool?
    public let watching: Bool?
    public let autoWatchRepo: Bool?
    public let runId: Int64?
}

// MARK: - Timestamp & Duration Formatting

private enum CITimeFormatter {
    private static let isoFrac: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static let isoBasic: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    static func parse(_ raw: String?) -> Date? {
        guard let s = raw?.trimmingCharacters(in: .whitespacesAndNewlines), !s.isEmpty else { return nil }
        return isoFrac.date(from: s) ?? isoBasic.date(from: s)
    }

    static func formatElapsed(seconds: Int) -> String {
        let total = max(0, seconds)
        if total < 60 {
            return String(localized: "{n} 秒").replacingOccurrences(of: "{n}", with: "\(total)")
        }
        let mins = total / 60
        let secs = total % 60
        if mins < 60 {
            if secs > 0 {
                return String(localized: "{m} 分 {s} 秒")
                    .replacingOccurrences(of: "{m}", with: "\(mins)")
                    .replacingOccurrences(of: "{s}", with: "\(secs)")
            }
            return String(localized: "{m} 分").replacingOccurrences(of: "{m}", with: "\(mins)")
        }
        let hrs = mins / 60
        let remM = mins % 60
        return String(localized: "{h} 小时 {m} 分")
            .replacingOccurrences(of: "{h}", with: "\(hrs)")
            .replacingOccurrences(of: "{m}", with: "\(remM)")
    }

    static func formatStepDuration(_ step: CIStepItem) -> String? {
        if step.status.lowercased() == "in_progress" {
            return String(localized: "运行中")
        }
        guard let s = parse(step.startedAt), let e = parse(step.completedAt),
              e.timeIntervalSinceReferenceDate >= s.timeIntervalSinceReferenceDate else { return nil }
        let sec = max(0, Int(e.timeIntervalSince(s).rounded()))
        return formatElapsed(seconds: sec)
    }
}

// MARK: - CI Status Glyph

private struct CIRunStatusGlyph: View {
    let status: String
    let conclusion: String?
    var size: CGFloat = 19

    @State private var isSpinning = false

    private var normalizedStatus: String { status.lowercased() }
    private var normalizedConclusion: String { (conclusion ?? "").lowercased() }

    var body: some View {
        Group {
            if normalizedStatus == "in_progress" {
                ZStack {
                    Circle()
                        .stroke(Color(red: 0.92, green: 0.42, blue: 0.08).opacity(0.18), lineWidth: 2.3)
                    Circle()
                        .trim(from: 0.08, to: 0.78)
                        .stroke(
                            Color(red: 0.90, green: 0.39, blue: 0.07),
                            style: StrokeStyle(lineWidth: 2.3, lineCap: .round)
                        )
                        .rotationEffect(.degrees(isSpinning ? 360 : 35))
                }
                .frame(width: size, height: size)
                .onAppear {
                    withAnimation(.linear(duration: 1.35).repeatForever(autoreverses: false)) {
                        isSpinning = true
                    }
                }
            } else if normalizedStatus == "queued" || normalizedStatus == "waiting" || normalizedStatus == "requested" || normalizedStatus == "pending" {
                Circle()
                    .strokeBorder(
                        Color(red: 0.92, green: 0.58, blue: 0.09),
                        style: StrokeStyle(lineWidth: 2.0, dash: [3, 2.5])
                    )
                    .frame(width: size, height: size)
            } else if normalizedConclusion == "success" {
                Image(systemName: "checkmark.circle.fill")
                    .font(.system(size: size, weight: .semibold))
                    .foregroundStyle(Color(red: 0.13, green: 0.68, blue: 0.35))
            } else if normalizedConclusion == "failure" || normalizedConclusion == "timed_out" {
                Image(systemName: "xmark.circle.fill")
                    .font(.system(size: size, weight: .semibold))
                    .foregroundStyle(Color(red: 0.89, green: 0.24, blue: 0.24))
            } else {
                Image(systemName: "minus.circle.fill")
                    .font(.system(size: size, weight: .semibold))
                    .foregroundStyle(.secondary)
            }
        }
        .frame(width: size + 2, height: size + 2, alignment: .center)
    }
}

// MARK: - Segmented Step Progress Bar

private struct CISegmentedStepBar: View {
    @Environment(\.colorScheme) private var colorScheme
    let steps: [CIStepItem]

    private func color(for step: CIStepItem) -> Color {
        let st = step.status.lowercased()
        let conc = (step.conclusion ?? "").lowercased()
        if st == "in_progress" {
            return colorScheme == .dark
                ? Color(red: 0.98, green: 0.52, blue: 0.14)
                : Color(red: 0.91, green: 0.40, blue: 0.08)
        }
        if st == "completed" {
            switch conc {
            case "success":
                return colorScheme == .dark
                    ? Color(red: 0.16, green: 0.78, blue: 0.42)
                    : Color(red: 0.11, green: 0.66, blue: 0.34)
            case "failure", "timed_out":
                return colorScheme == .dark
                    ? Color(red: 0.95, green: 0.31, blue: 0.31)
                    : Color(red: 0.86, green: 0.21, blue: 0.21)
            default:
                return colorScheme == .dark
                    ? Color.white.opacity(0.22)
                    : Color.black.opacity(0.16)
            }
        }
        return colorScheme == .dark
            ? Color.white.opacity(0.13)
            : Color.black.opacity(0.09)
    }

    var body: some View {
        let visibleSteps = steps.count > 28 ? Array(steps.prefix(28)) : steps
        HStack(spacing: visibleSteps.count > 16 ? 3.5 : 4.5) {
            ForEach(visibleSteps) { step in
                Capsule(style: .continuous)
                    .fill(color(for: step))
                    .frame(maxWidth: .infinity)
                    .frame(height: 4.5)
            }
        }
    }
}

// MARK: - Isolated Equatable Gear Menu (prevents SwiftUI Menu scroll reset on parent updates)

private struct CIWorkflowGearMenu: View, Equatable {
    struct JobOption: Equatable, Identifiable {
        let id: Int64
        let index: Int
        let name: String
        let completedSteps: Int
        let totalSteps: Int
    }

    let runId: String
    let runURL: String
    let autoWatchRepo: Bool
    let selectedJobIndex: Int
    let jobs: [JobOption]
    let hasToggleAutoWatch: Bool
    let hasHide: Bool
    let onSelectJob: (Int) -> Void
    let onToggleAutoWatchRepo: (Bool) -> Void
    let onOpenURL: (URL) -> Void
    let onHide: () -> Void

    static func == (lhs: CIWorkflowGearMenu, rhs: CIWorkflowGearMenu) -> Bool {
        lhs.runId == rhs.runId
            && lhs.runURL == rhs.runURL
            && lhs.autoWatchRepo == rhs.autoWatchRepo
            && lhs.selectedJobIndex == rhs.selectedJobIndex
            && lhs.jobs == rhs.jobs
            && lhs.hasToggleAutoWatch == rhs.hasToggleAutoWatch
            && lhs.hasHide == rhs.hasHide
    }

    var body: some View {
        Menu {
            if jobs.count > 1 {
                Menu {
                    ForEach(jobs) { job in
                        Button {
                            onSelectJob(job.index)
                        } label: {
                            Label(
                                "\(job.name) (\(job.completedSteps)/\(job.totalSteps))",
                                systemImage: job.index == selectedJobIndex ? "checkmark" : "circle"
                            )
                        }
                    }
                } label: {
                    Label(String(localized: "切换 Job"), systemImage: "square.stack")
                }
            }
            if hasToggleAutoWatch {
                Button {
                    onToggleAutoWatchRepo(!autoWatchRepo)
                } label: {
                    Label(
                        String(localized: "本仓库新 CI 自动通知"),
                        systemImage: autoWatchRepo ? "checkmark.circle.fill" : "bell.badge"
                    )
                }
            }
            if let u = URL(string: runURL), (u.scheme == "https" || u.scheme == "http") {
                Button {
                    onOpenURL(u)
                } label: {
                    Label(String(localized: "在 GitHub 打开"), systemImage: "safari")
                }
            }
            if hasHide {
                Divider()
                Button(role: .destructive) {
                    onHide()
                } label: {
                    Label(String(localized: "隐藏此卡片"), systemImage: "eye.slash")
                }
            }
        } label: {
            Image(systemName: "gearshape")
                .font(.system(size: 17, weight: .regular))
                .foregroundStyle(Color(uiColor: .secondaryLabel))
                .frame(width: 28, height: 28, alignment: .center)
                .contentShape(Rectangle())
        }
        .tint(Color(uiColor: .secondaryLabel))
    }
}

// MARK: - Main CI Workflow Progress Card

public struct CIWorkflowCardView: View, Equatable {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.openURL) private var openURL

    public let run: CIRunItem
    public var onRefresh: (() async -> Void)? = nil
    public var onToggleWatch: ((Bool) async -> Void)? = nil
    public var onToggleAutoWatchRepo: ((Bool) async -> Void)? = nil
    public var onHide: (() -> Void)? = nil

    public static func == (lhs: CIWorkflowCardView, rhs: CIWorkflowCardView) -> Bool {
        lhs.run == rhs.run
            && (lhs.onRefresh != nil) == (rhs.onRefresh != nil)
            && (lhs.onToggleWatch != nil) == (rhs.onToggleWatch != nil)
            && (lhs.onToggleAutoWatchRepo != nil) == (rhs.onToggleAutoWatchRepo != nil)
            && (lhs.onHide != nil) == (rhs.onHide != nil)
    }

    @State private var selectedJobIndex: Int
    @State private var userSelectedJob: Bool = false
    @State private var isExpanded: Bool = false
    @State private var isRefreshing: Bool = false

    public init(
        run: CIRunItem,
        onRefresh: (() async -> Void)? = nil,
        onToggleWatch: ((Bool) async -> Void)? = nil,
        onToggleAutoWatchRepo: ((Bool) async -> Void)? = nil,
        onHide: (() -> Void)? = nil
    ) {
        self.run = run
        self.onRefresh = onRefresh
        self.onToggleWatch = onToggleWatch
        self.onToggleAutoWatchRepo = onToggleAutoWatchRepo
        self.onHide = onHide
        let jobCount = run.jobs?.count ?? 0
        let safeIdx = max(0, min(run.primaryJobIndex, max(0, jobCount - 1)))
        _selectedJobIndex = State(initialValue: safeIdx)
    }

    private var jobs: [CIJobItem] { run.jobs ?? [] }

    private var activeJob: CIJobItem? {
        guard !jobs.isEmpty else { return nil }
        let idx = max(0, min(selectedJobIndex, jobs.count - 1))
        return jobs[idx]
    }

    private func localizedJobStatus(_ job: CIJobItem) -> (text: String, color: Color) {
        let st = job.status.lowercased()
        let conc = (job.conclusion ?? "").lowercased()
        if st == "in_progress" {
            return (String(localized: "运行中"), .secondary)
        }
        if st == "queued" || st == "waiting" || st == "requested" || st == "pending" {
            return (String(localized: "排队中"), .secondary)
        }
        switch conc {
        case "success":
            return (String(localized: "已通过"), Color(red: 0.12, green: 0.66, blue: 0.34))
        case "failure", "timed_out":
            return (String(localized: "失败"), Color(red: 0.88, green: 0.22, blue: 0.22))
        case "cancelled":
            return (String(localized: "已取消"), .secondary)
        default:
            return (String(localized: "已结束"), .secondary)
        }
    }

    private var cardBackground: Color {
        colorScheme == .dark
            ? Color(uiColor: .secondarySystemBackground)
            : Color(uiColor: .systemBackground)
    }

    private var cardBorder: Color {
        colorScheme == .dark
            ? Color.white.opacity(0.11)
            : Color.black.opacity(0.08)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            headerSection
            if let job = activeJob, let steps = job.steps, !steps.isEmpty {
                CISegmentedStepBar(steps: steps)
                    .padding(.top, 14)
                    .padding(.bottom, 11)
            }
            if let job = activeJob {
                summaryRow(job: job)
            }
            if isExpanded {
                expandedSection
            }
            actionRow
                .padding(.top, 14)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
        .background(cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .strokeBorder(cardBorder, lineWidth: 0.9)
        )
        .shadow(
            color: colorScheme == .dark ? Color.black.opacity(0.24) : Color.black.opacity(0.045),
            radius: colorScheme == .dark ? 8 : 10,
            x: 0,
            y: 2
        )
        .onChange(of: run.primaryJobIndex) { _, newIdx in
            if !userSelectedJob {
                selectedJobIndex = max(0, min(newIdx, max(0, jobs.count - 1)))
            }
        }
    }

    // MARK: - Header

    private var headerSection: some View {
        HStack(alignment: .top, spacing: 10) {
            CIRunStatusGlyph(status: run.status, conclusion: run.conclusion, size: 19)
                .padding(.top, 2)

            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 6) {
                    Text(run.workflowName)
                        .font(.system(size: 16.5, weight: .semibold))
                        .foregroundStyle(.primary)
                        .lineLimit(1)

                    if let u = URL(string: run.url), (u.scheme == "https" || u.scheme == "http") {
                        Button {
                            openURL(u)
                        } label: {
                            Image(systemName: "arrow.up.forward.square")
                                .font(.system(size: 13.5, weight: .medium))
                                .foregroundStyle(.secondary.opacity(0.8))
                        }
                        .buttonStyle(.plain)
                    }
                }

                HStack(spacing: 5) {
                    Text("\(run.owner)/\(run.repo)")
                        .font(.system(size: 13.5, weight: .regular))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    Text("·")
                        .font(.system(size: 13.5, weight: .regular))
                        .foregroundStyle(.secondary)
                    Text(run.headBranch)
                        .font(.system(size: 13.5, weight: .regular))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)

                    if run.totalJobs > 1 {
                        Text("\(run.completedJobs)/\(run.totalJobs)")
                            .font(.system(size: 10.5, weight: .medium).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .fixedSize(horizontal: true, vertical: false)
                            .padding(.horizontal, 5.5)
                            .padding(.vertical, 1.5)
                            .background(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.055))
                            .clipShape(Capsule())
                            .layoutPriority(1)
                    }
                }
                .environment(\.layoutDirection, .leftToRight)
            }

            Spacer(minLength: 8)

            CIWorkflowGearMenu(
                runId: run.id,
                runURL: run.url,
                autoWatchRepo: run.autoWatchRepo ?? false,
                selectedJobIndex: selectedJobIndex,
                jobs: jobs.enumerated().map { idx, job in
                    CIWorkflowGearMenu.JobOption(
                        id: job.id,
                        index: idx,
                        name: job.name,
                        completedSteps: job.completedSteps,
                        totalSteps: job.totalSteps
                    )
                },
                hasToggleAutoWatch: onToggleAutoWatchRepo != nil,
                hasHide: onHide != nil,
                onSelectJob: { idx in
                    withAnimation(.easeInOut(duration: 0.18)) {
                        userSelectedJob = true
                        selectedJobIndex = idx
                    }
                },
                onToggleAutoWatchRepo: { next in
                    if let onToggleAutoWatchRepo {
                        Task { await onToggleAutoWatchRepo(next) }
                    }
                },
                onOpenURL: { u in
                    openURL(u)
                },
                onHide: {
                    onHide?()
                }
            )
            .equatable()
        }
    }

    // MARK: - Step Summary Row

    private func summaryRow(job: CIJobItem) -> some View {
        let statusInfo = localizedJobStatus(job)
        let currentStepText = (job.currentStep ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let startDate = CITimeFormatter.parse(job.startedAt) ?? CITimeFormatter.parse(run.startedAt)
        let endDate = run.isActive ? nil : (CITimeFormatter.parse(job.completedAt) ?? CITimeFormatter.parse(run.updatedAt))
        let stepsDonePrefix = String(localized: "已结束 {done}/{total} 个步骤")
            .replacingOccurrences(of: "{done}", with: "\(job.completedSteps)")
            .replacingOccurrences(of: "{total}", with: "\(job.totalSteps)")

        let jobSummaryText = Group {
            if currentStepText.isEmpty {
                Text("\(job.name) · ")
                    .foregroundStyle(.secondary)
                + Text(statusInfo.text)
                    .foregroundStyle(statusInfo.color)
            } else {
                Text("\(job.name) · ")
                    .foregroundStyle(.secondary)
                + Text(statusInfo.text)
                    .foregroundStyle(statusInfo.color)
                + Text(" · \(currentStepText)")
                    .foregroundStyle(.secondary)
            }
        }
        .font(.system(size: 13, weight: .regular))
        .lineLimit(2)
        .fixedSize(horizontal: false, vertical: true)

        let stepsExpandButton = Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            withAnimation(.spring(response: 0.28, dampingFraction: 0.92)) {
                isExpanded.toggle()
            }
        } label: {
            HStack(spacing: 4) {
                if let startDate, run.isActive {
                    TimelineView(.periodic(from: .now, by: 1)) { ctx in
                        let elapsed = CITimeFormatter.formatElapsed(seconds: Int(ctx.date.timeIntervalSince(startDate)))
                        Text("\(stepsDonePrefix) · \(elapsed)")
                            .font(.system(size: 12.5, weight: .regular).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .lineLimit(1)
                            .minimumScaleFactor(0.85)
                    }
                } else if let startDate, let endDate,
                          endDate.timeIntervalSinceReferenceDate >= startDate.timeIntervalSinceReferenceDate {
                    let elapsed = CITimeFormatter.formatElapsed(seconds: Int(endDate.timeIntervalSince(startDate)))
                    Text("\(stepsDonePrefix) · \(elapsed)")
                        .font(.system(size: 12.5, weight: .regular).monospacedDigit())
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                } else {
                    Text(stepsDonePrefix)
                        .font(.system(size: 12.5, weight: .regular).monospacedDigit())
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
                Image(systemName: isExpanded ? "chevron.up" : "chevron.down")
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundStyle(.secondary.opacity(0.8))
            }
            .padding(.vertical, 2)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)

        return ViewThatFits(in: .horizontal) {
            HStack(alignment: .center, spacing: 10) {
                jobSummaryText
                    .frame(minWidth: 130, maxWidth: .infinity, alignment: .leading)
                stepsExpandButton
                    .fixedSize(horizontal: true, vertical: false)
            }

            VStack(alignment: .leading, spacing: 4) {
                jobSummaryText
                    .frame(maxWidth: .infinity, alignment: .leading)
                HStack {
                    Spacer(minLength: 0)
                    stepsExpandButton
                }
            }
        }
    }

    // MARK: - Expanded Multi-Job + Step Details Drawer

    private var expandedSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            Divider()
                .opacity(colorScheme == .dark ? 0.5 : 0.7)
                .padding(.top, 11)

            if jobs.count > 1 {
                ScrollViewReader { jobProxy in
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(Array(jobs.enumerated()), id: \.element.id) { idx, job in
                                let selected = idx == selectedJobIndex
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.easeInOut(duration: 0.16)) {
                                        userSelectedJob = true
                                        selectedJobIndex = idx
                                    }
                                } label: {
                                    HStack(spacing: 5) {
                                        miniJobIcon(job)
                                        Text(job.name)
                                            .font(.system(size: 12, weight: selected ? .semibold : .medium))
                                            .foregroundStyle(selected ? .primary : .secondary)
                                        Text("\(job.completedSteps)/\(job.totalSteps)")
                                            .font(.system(size: 11, weight: .regular).monospacedDigit())
                                            .foregroundStyle(.secondary)
                                    }
                                    .padding(.horizontal, 9)
                                    .padding(.vertical, 5)
                                    .background(
                                        selected
                                            ? (colorScheme == .dark ? Color.white.opacity(0.13) : Color.black.opacity(0.07))
                                            : Color.clear
                                    )
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule()
                                            .strokeBorder(
                                                selected
                                                    ? (colorScheme == .dark ? Color.white.opacity(0.22) : Color.black.opacity(0.14))
                                                    : Color.primary.opacity(0.08),
                                                lineWidth: 0.8
                                            )
                                    )
                                }
                                .buttonStyle(.plain)
                                .id(idx)
                            }
                        }
                    }
                    .onAppear {
                        jobProxy.scrollTo(selectedJobIndex, anchor: .center)
                    }
                }
            }

            if let job = activeJob, let steps = job.steps, !steps.isEmpty {
                VStack(alignment: .leading, spacing: 6.5) {
                    ForEach(steps) { step in
                        HStack(spacing: 8) {
                            stepStatusIcon(step)
                                .frame(width: 15, height: 15, alignment: .center)

                            Text(step.name)
                                .font(.system(size: 12.5, weight: step.status == "in_progress" || step.conclusion == "failure" ? .medium : .regular))
                                .foregroundStyle(stepTitleColor(step))
                                .lineLimit(1)

                            Spacer(minLength: 8)

                            if let dur = CITimeFormatter.formatStepDuration(step) {
                                Text(dur)
                                    .font(.system(size: 11.5, weight: .regular).monospacedDigit())
                                    .foregroundStyle(step.status == "in_progress" ? Color(red: 0.90, green: 0.40, blue: 0.08) : .secondary)
                            }
                        }
                    }
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 9)
                .background(
                    colorScheme == .dark
                        ? Color.white.opacity(0.045)
                        : Color.black.opacity(0.028)
                )
                .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
            }
        }
    }

    @ViewBuilder
    private func miniJobIcon(_ job: CIJobItem) -> some View {
        let st = job.status.lowercased()
        let conc = (job.conclusion ?? "").lowercased()
        if st == "in_progress" {
            Circle()
                .fill(Color(red: 0.92, green: 0.42, blue: 0.08))
                .frame(width: 7, height: 7)
        } else if st == "completed" && conc == "success" {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 11))
                .foregroundStyle(Color(red: 0.13, green: 0.68, blue: 0.35))
        } else if st == "completed" && (conc == "failure" || conc == "timed_out") {
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: 11))
                .foregroundStyle(Color(red: 0.89, green: 0.24, blue: 0.24))
        } else {
            Circle()
                .strokeBorder(Color.secondary.opacity(0.55), lineWidth: 1.2)
                .frame(width: 7, height: 7)
        }
    }

    @ViewBuilder
    private func stepStatusIcon(_ step: CIStepItem) -> some View {
        let st = step.status.lowercased()
        let conc = (step.conclusion ?? "").lowercased()
        if st == "in_progress" {
            CIRunStatusGlyph(status: "in_progress", conclusion: nil, size: 12)
        } else if st == "completed" && conc == "success" {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 12.5))
                .foregroundStyle(Color(red: 0.13, green: 0.68, blue: 0.35))
        } else if st == "completed" && (conc == "failure" || conc == "timed_out") {
            Image(systemName: "xmark.circle.fill")
                .font(.system(size: 12.5))
                .foregroundStyle(Color(red: 0.89, green: 0.24, blue: 0.24))
        } else if st == "completed" && conc == "skipped" {
            Image(systemName: "slash.circle")
                .font(.system(size: 12))
                .foregroundStyle(.secondary.opacity(0.55))
        } else {
            Image(systemName: "circle")
                .font(.system(size: 11.5))
                .foregroundStyle(.secondary.opacity(0.45))
        }
    }

    private func stepTitleColor(_ step: CIStepItem) -> Color {
        if step.conclusion?.lowercased() == "failure" || step.conclusion?.lowercased() == "timed_out" {
            return Color(red: 0.89, green: 0.24, blue: 0.24)
        }
        if step.status.lowercased() == "in_progress" {
            return .primary
        }
        if step.status.lowercased() == "completed" {
            return .secondary
        }
        return .secondary.opacity(0.65)
    }

    // MARK: - Bottom Action Row

    private var actionRow: some View {
        HStack(spacing: 12) {
            Button {
                guard !isRefreshing else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                isRefreshing = true
                Task {
                    await onRefresh?()
                    await MainActor.run { isRefreshing = false }
                }
            } label: {
                Image(systemName: "arrow.triangle.2.circlepath")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(.primary.opacity(0.85))
                    .rotationEffect(.degrees(isRefreshing ? 360 : 0))
                    .animation(isRefreshing ? .linear(duration: 0.65).repeatForever(autoreverses: false) : .default, value: isRefreshing)
                    .frame(width: 36, height: 36)
                    .background(
                        Circle()
                            .fill(colorScheme == .dark ? Color.white.opacity(0.09) : Color.black.opacity(0.055))
                    )
            }
            .buttonStyle(.plain)

            Spacer()

            if !run.isActive {
                Button {
                    if let u = URL(string: run.url), (u.scheme == "https" || u.scheme == "http") {
                        openURL(u)
                    }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: run.isFailed ? "doc.text.magnifyingglass" : "arrow.up.forward")
                            .font(.system(size: 12.5, weight: .semibold))
                        Text(run.isFailed ? String(localized: "查看失败日志") : String(localized: "查看详情"))
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.78)
                    }
                    .foregroundStyle(run.isFailed ? Color(red: 0.89, green: 0.24, blue: 0.24) : .primary)
                    .padding(.horizontal, 16)
                    .frame(height: 36)
                    .background(
                        Capsule()
                            .fill(
                                run.isFailed
                                    ? Color(red: 0.89, green: 0.24, blue: 0.24).opacity(colorScheme == .dark ? 0.18 : 0.10)
                                    : (colorScheme == .dark ? Color.white.opacity(0.11) : Color.black.opacity(0.065))
                            )
                    )
                }
                .buttonStyle(.plain)
            } else {
                Button {
                    UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                    let nextWatch = !run.watching
                    Task { await onToggleWatch?(nextWatch) }
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: run.watching ? "bell.badge.fill" : "bell")
                            .font(.system(size: 13.5, weight: .semibold))
                        Text(run.watching ? String(localized: "已开启通知") : String(localized: "开启通知"))
                            .font(.system(size: 13.5, weight: .semibold))
                            .lineLimit(1)
                            .minimumScaleFactor(0.78)
                    }
                    .foregroundStyle(notifyForegroundColor)
                    .padding(.horizontal, 18)
                    .frame(height: 36)
                    .background(Capsule().fill(notifyBackgroundColor))
                    .overlay(
                        Capsule()
                            .strokeBorder(run.watching ? Color.indigo.opacity(0.35) : .clear, lineWidth: run.watching ? 1.0 : 0)
                    )
                }
                .buttonStyle(.plain)
            }
        }
    }

    private var notifyBackgroundColor: Color {
        if run.watching {
            return Color.indigo.opacity(colorScheme == .dark ? 0.24 : 0.12)
        }
        return colorScheme == .dark
            ? Color.white.opacity(0.93)
            : Color(red: 0.08, green: 0.08, blue: 0.10)
    }

    private var notifyForegroundColor: Color {
        if run.watching {
            return colorScheme == .dark
                ? Color(red: 0.56, green: 0.62, blue: 1.0)
                : Color(red: 0.31, green: 0.33, blue: 0.85)
        }
        return colorScheme == .dark
            ? Color(red: 0.08, green: 0.08, blue: 0.10)
            : .white
    }
}
