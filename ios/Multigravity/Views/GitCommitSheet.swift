import SwiftUI

/// 默认提交信息：只列文件名，让用户在此基础上改写；真正有语义的信息交给用户或 Agent。
func suggestCommitMessage(for files: [GitFileStatus]) -> String {
    guard !files.isEmpty else { return "" }
    let names = files.map { ($0.path as NSString).lastPathComponent }
    return names.count <= 3 ? "update " + names.joined(separator: ", ") : "update \(names.count) files"
}

/// 直接调用网关提交 / 推送，不再消耗一轮 Agent 对话。
public struct GitCommitSheet: View {
    @Bindable var viewModel: ChatViewModel
    /// 「让 Agent 写提交信息并提交」：保留原有行为，由 ChatView 把指令放进输入框。
    let onDelegateToAgent: () -> Void
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    @State private var unchecked: Set<String> = []
    @State private var message: String = ""
    @State private var messageEdited = false
    @State private var detent: PresentationDetent = .medium
    @State private var availableBranches: [String] = []
    @State private var showCreateBranchAlert: Bool = false
    @State private var newBranchName: String = ""
    @State private var fileToDiscard: GitFileStatus? = nil
    @State private var isMutatingGit: Bool = false
    @State private var showPushConfirm: Bool = false
    @State private var pendingPushMessage: String = ""
    @State private var pendingPushPaths: [String] = []
    @State private var pendingPushBranch: String = ""
    @State private var pendingPushCount: Int = 0
    @State private var gitErrorMessage: String? = nil
    @State private var showWorktreePRSheet: Bool = false
    @State private var prTitleInput: String = ""
    @State private var prBodyInput: String = ""
    @State private var isCreatingPR: Bool = false
    @State private var createdPRURL: String? = nil

    public init(viewModel: ChatViewModel, onDelegateToAgent: @escaping () -> Void) {
        self.viewModel = viewModel
        self.onDelegateToAgent = onDelegateToAgent
    }

    public var body: some View {
        NavigationStack {
            Group {
                if let state = viewModel.gitSheet {
                    content(state)
                } else {
                    Color.clear
                }
            }
            .navigationTitle("提交改动")
            .navigationBarTitleDisplayMode(.inline)
        }
        .presentationDetents([.medium, .large], selection: $detent)
        .presentationDragIndicator(.visible)
        .task { await loadBranches() }
        .alert("新建并切换分支", isPresented: $showCreateBranchAlert) {
            TextField("输入新分支名（如 feat/xxx）", text: $newBranchName)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
            Button("取消", role: .cancel) { newBranchName = "" }
            Button("创建并切换") {
                let name = newBranchName.trimmingCharacters(in: .whitespacesAndNewlines)
                newBranchName = ""
                guard !name.isEmpty else { return }
                checkoutBranch(name, create: true)
            }
        }
        .alert("确定丢弃该文件改动？", isPresented: Binding(
            get: { fileToDiscard != nil },
            set: { if !$0 { fileToDiscard = nil } }
        )) {
            Button("取消", role: .cancel) { fileToDiscard = nil }
            Button("丢弃改动", role: .destructive) {
                if let file = fileToDiscard {
                    discardFile(file)
                }
                fileToDiscard = nil
            }
        } message: {
            Text(fileToDiscard?.path ?? "")
        }
        .confirmationDialog(
            "确认提交并推送？",
            isPresented: $showPushConfirm,
            titleVisibility: .visible
        ) {
            Button("确认提交并推送") {
                viewModel.commitGit(message: pendingPushMessage, paths: pendingPushPaths, push: true)
            }
            Button("仅本地提交") {
                viewModel.commitGit(message: pendingPushMessage, paths: pendingPushPaths, push: false)
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("将提交 \(pendingPushCount) 个文件的改动并推送到分支 \(pendingPushBranch) 的远程仓库。")
        }
        .alert("Git 操作失败", isPresented: Binding(
            get: { gitErrorMessage != nil },
            set: { if !$0 { gitErrorMessage = nil } }
        )) {
            Button("确定", role: .cancel) { gitErrorMessage = nil }
        } message: {
            Text(gitErrorMessage ?? "")
        }
        .sheet(isPresented: $showWorktreePRSheet) {
            NavigationStack {
                Form {
                    Section(header: Text("Pull Request 信息")) {
                        TextField("PR 标题（留空自动生成）", text: $prTitleInput)
                        TextField("PR 说明（可选）", text: $prBodyInput, axis: .vertical)
                            .lineLimit(3...6)
                    }
                    if let urlStr = createdPRURL, !urlStr.isEmpty {
                        Section(header: Text("已创建 / 更新 PR")) {
                            Button {
                                if let u = Self.validatedWebURL(urlStr) { openURL(u) }
                            } label: {
                                Label(urlStr, systemImage: "arrow.up.right.square")
                                    .font(.system(size: 13))
                            }
                        }
                    }
                }
                .navigationTitle("创建 / 更新 Worktree PR")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button("关闭") { showWorktreePRSheet = false }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(isCreatingPR ? String(localized: "提交中...") : String(localized: "提交 PR")) {
                            submitWorktreePR()
                        }
                        .fontWeight(.semibold)
                        .disabled(isCreatingPR)
                    }
                }
            }
            .presentationDetents([.medium])
        }
    }

    private func loadBranches() async {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        if let resp = try? await APIClient.shared.gitListBranches(cascadeId: viewModel.cascadeId, baseURL: gwUrl) {
            availableBranches = resp.branches ?? []
        }
    }

    private func checkoutBranch(_ branch: String, create: Bool) {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isMutatingGit = true
        Task {
            defer { isMutatingGit = false }
            do {
                _ = try await APIClient.shared.gitCheckoutBranch(
                    cascadeId: viewModel.cascadeId,
                    branch: branch,
                    create: create,
                    baseURL: gwUrl
                )
                await loadBranches()
                viewModel.refreshGitStatus()
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    private func discardFile(_ file: GitFileStatus) {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isMutatingGit = true
        Task {
            defer { isMutatingGit = false }
            do {
                try await APIClient.shared.gitDiscardFile(
                    cascadeId: viewModel.cascadeId,
                    path: file.path,
                    baseURL: gwUrl
                )
                viewModel.refreshGitStatus()
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    private func submitWorktreePR() {
        guard let gwUrl = AppSettings.shared.gatewayURL, !viewModel.cascadeId.isEmpty else { return }
        isCreatingPR = true
        Task { @MainActor in
            defer { isCreatingPR = false }
            do {
                let resp = try await APIClient.shared.updateWorktreePR(
                    cascadeId: viewModel.cascadeId,
                    title: prTitleInput.trimmingCharacters(in: .whitespacesAndNewlines),
                    body: prBodyInput.trimmingCharacters(in: .whitespacesAndNewlines),
                    commitMessage: message.trimmingCharacters(in: .whitespacesAndNewlines),
                    baseURL: gwUrl
                )
                createdPRURL = resp.prUrl
                viewModel.refreshGitStatus()
                if let urlStr = resp.prUrl, !urlStr.isEmpty, let u = Self.validatedWebURL(urlStr) {
                    openURL(u)
                }
            } catch {
                gitErrorMessage = error.localizedDescription
            }
        }
    }

    @ViewBuilder
    private func content(_ state: GitSheetState) -> some View {
        if let result = state.result, result.committed {
            committedView(result, state: state)
        } else if state.isLoading && state.status == nil {
            VStack(spacing: 12) {
                ProgressView()
                Text("正在读取 Git 状态...").font(.system(size: 13)).foregroundColor(.secondary)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let err = state.error, state.status == nil {
            VStack(spacing: 14) {
                notice(err, icon: "exclamationmark.triangle.fill", tint: .orange)
                Button("改为让 Agent 提交") { onDelegateToAgent() }
                    .mgyGlassButtonStyle()
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        } else if let status = state.status {
            statusView(status, state: state)
        }
    }

    // MARK: - 变更列表 + 提交

    private func statusView(_ status: GitStatusResponse, state: GitSheetState) -> some View {
        let selected = status.files.map(\.path).filter { !unchecked.contains($0) }
        // 全选时传空数组 = 提交全部（含之后新出现的），部分选择时才传明确路径
        let pathsArg = selected.count == status.files.count ? [] : selected
        let canCommit = !state.isWorking && !message.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !selected.isEmpty

        return List {
            Section {
                branchHeader(status)
            }
            if let prs = status.pullRequests, !prs.isEmpty {
                Section("GitHub Pull Requests") {
                    ForEach(prs) { pr in
                        pullRequestRow(pr)
                    }
                    if status.isWorktree == true {
                        Button {
                            createdPRURL = nil
                            showWorktreePRSheet = true
                        } label: {
                            Label("同步更新 Worktree PR", systemImage: "arrow.triangle.pull")
                                .font(.system(size: 13.5, weight: .semibold))
                                .foregroundColor(.indigo)
                        }
                    }
                }
            } else if status.isWorktree == true {
                Section("Worktree Pull Request") {
                    Button {
                        createdPRURL = nil
                        showWorktreePRSheet = true
                    } label: {
                        Label("创建 / 更新 Worktree PR", systemImage: "arrow.triangle.pull")
                            .font(.system(size: 13.5, weight: .semibold))
                            .foregroundColor(.indigo)
                    }
                }
            }
            if status.clean {
                Section {
                    notice(String(localized: "工作区没有可提交的改动"), icon: "checkmark.circle.fill", tint: .green)
                    if status.ahead > 0, status.upstream != nil {
                        Button {
                            viewModel.retryGitPush()
                        } label: {
                            Text(state.isWorking ? String(localized: "推送中...") : String(localized: "推送 \(status.ahead) 个未推送的提交", locale: AppUILanguage.westernDigitLocale))
                                .frame(maxWidth: .infinity)
                        }
                        .mgyGlassButtonStyle()
                        .disabled(state.isWorking)
                    }
                    if let err = state.actionError {
                        Text(err).font(.system(size: 12)).foregroundColor(.red)
                    }
                }
            } else {
                Section("变更文件") {
                    ForEach(status.files) { file in
                        fileRow(file)
                    }
                }
                Section {
                    Button { onDelegateToAgent() } label: {
                        Text("让 Agent 提交").font(.system(size: 16, weight: .semibold)).frame(maxWidth: .infinity)
                    }
                    .mgyGlassButtonStyle(prominent: true)
                    .tint(.blue)
                    .controlSize(.large)
                    .disabled(state.isWorking)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                }
                Section("提交信息") {
                    // 只有用户输入才走这个 Binding 的 set，程序刷新建议文案不会把它标记成「已手改」
                    TextField("提交信息", text: Binding(
                        get: { message },
                        set: { message = $0; messageEdited = true }
                    ), axis: .vertical)
                        .lineLimit(2...5)
                    if let err = state.actionError {
                        Text(err).font(.system(size: 12)).foregroundColor(.red)
                    }
                }
                Section {
                    HStack(spacing: 10) {
                        Button {
                            viewModel.commitGit(message: message, paths: pathsArg, push: false)
                        } label: {
                            Text("提交").frame(maxWidth: .infinity)
                        }
                        .mgyGlassButtonStyle()
                        .disabled(!canCommit)

                        Button {
                            pendingPushMessage = message
                            pendingPushPaths = pathsArg
                            pendingPushBranch = status.branch
                            pendingPushCount = selected.count
                            showPushConfirm = true
                        } label: {
                            Text(state.isWorking ? String(localized: "处理中...") : String(localized: "提交并推送")).frame(maxWidth: .infinity)
                        }
                        .mgyGlassButtonStyle()
                        .tint(.blue)
                        .disabled(!canCommit)
                    }
                    .controlSize(.large)
                    .listRowBackground(Color.clear)
                    .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))
                }
            }
        }
        .onChange(of: status.files.count, initial: true) { _, count in
            // 文件多到半屏放不下时默认全屏（只升不降，避免用户手动拉到全屏后又被缩回）
            if count > 3 { detent = .large }
        }
        .onAppear { refreshSuggestion(status) }
        .onChange(of: status.files) { _, _ in refreshSuggestion(status) }
        .onChange(of: unchecked) { _, _ in refreshSuggestion(status) }
    }

    private func refreshSuggestion(_ status: GitStatusResponse) {
        guard !messageEdited else { return }
        message = suggestCommitMessage(for: status.files.filter { !unchecked.contains($0.path) })
    }

    private func branchHeader(_ status: GitStatusResponse) -> some View {
        let repoLabel: String = {
            if let t = status.githubTarget, !t.owner.isEmpty, !t.repo.isEmpty {
                return "\(t.owner)/\(t.repo)"
            }
            return status.repoName
        }()
        return HStack(spacing: 8) {
            Text(repoLabel)
                .font(.system(size: 13))
                .foregroundColor(.secondary)
                .lineLimit(1)
            Menu {
                if availableBranches.isEmpty {
                    Text("暂无可选分支")
                } else {
                    ForEach(availableBranches, id: \.self) { b in
                        Button {
                            checkoutBranch(b, create: false)
                        } label: {
                            Label(b, systemImage: b == status.branch ? "checkmark" : "arrow.triangle.branch")
                        }
                    }
                }
                Divider()
                Button {
                    showCreateBranchAlert = true
                } label: {
                    Label("新建分支...", systemImage: "plus")
                }
            } label: {
                HStack(spacing: 4) {
                    Text(status.branch)
                        .font(.system(size: 12, design: .monospaced))
                    Image(systemName: "chevron.down")
                        .font(.system(size: 9, weight: .bold))
                }
                .foregroundColor(.indigo)
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Color.indigo.opacity(0.14))
                .clipShape(RoundedRectangle(cornerRadius: 6))
            }
            .disabled(isMutatingGit)
            if status.ahead > 0 {
                Text("↑\(status.ahead)").font(.system(size: 12, design: .monospaced)).foregroundColor(.secondary)
            }
            if status.behind > 0 {
                Text("↓\(status.behind)").font(.system(size: 12, design: .monospaced)).foregroundColor(.orange)
            }
            if status.upstream == nil && !status.detached {
                Text("未设置上游").font(.system(size: 11)).foregroundColor(.secondary)
            }
            Spacer()
        }
    }

    private static func validatedWebURL(_ raw: String) -> URL? {
        guard let url = URL(string: raw.trimmingCharacters(in: .whitespacesAndNewlines)),
              let scheme = url.scheme?.lowercased(),
              (scheme == "http" || scheme == "https"),
              let host = url.host,
              !host.isEmpty else {
            return nil
        }
        return url
    }

    private func pullRequestRow(_ pr: GitPullRequestItem) -> some View {
        let stateUpper = pr.state.uppercased()
        let stateTint: Color = {
            switch stateUpper {
            case "MERGED": return .blue
            case "DRAFT": return .secondary
            case "CLOSED": return .red
            default: return .green
            }
        }()
        return Button {
            if let url = Self.validatedWebURL(pr.url) {
                openURL(url)
            }
        } label: {
            HStack(spacing: 10) {
                Text(stateUpper)
                    .font(.system(size: 10, weight: .bold, design: .monospaced))
                    .foregroundColor(stateTint)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2.5)
                    .background(stateTint.opacity(0.14))
                    .clipShape(RoundedRectangle(cornerRadius: 5, style: .continuous))

                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 5) {
                        if pr.number > 0 {
                            Text("#\(pr.number)")
                                .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                                .foregroundColor(.secondary)
                        }
                        Text(pr.title)
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundColor(.primary)
                            .lineLimit(1)
                    }
                    if let head = pr.headRefName, let base = pr.baseRefName, !head.isEmpty, !base.isEmpty {
                        Text("\(head) → \(base)")
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .environment(\.layoutDirection, .leftToRight)
                    }
                }
                Spacer()
                if !pr.url.isEmpty {
                    Image(systemName: "arrow.up.right.square")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                        .flipsForRightToLeftLayoutDirection(true)
                }
            }
        }
        .buttonStyle(.plain)
    }

    private func fileRow(_ file: GitFileStatus) -> some View {
        let isOn = !unchecked.contains(file.path)
        let (label, tint): (String, Color) = {
            switch file.status {
            case "ADDED": return ("A", .green)
            case "UNTRACKED": return ("U", .green)
            case "DELETED": return ("D", .red)
            case "RENAMED": return ("R", .blue)
            case "CONFLICT": return ("!", .red)
            default: return ("M", .orange)
            }
        }()
        let dir = (file.path as NSString).deletingLastPathComponent
        return Button {
            if isOn { unchecked.insert(file.path) } else { unchecked.remove(file.path) }
        } label: {
            HStack(spacing: 10) {
                Image(systemName: isOn ? "checkmark.circle.fill" : "circle")
                    .foregroundColor(isOn ? .accentColor : .secondary)
                Text(label)
                    .font(.system(size: 12, weight: .bold, design: .monospaced))
                    .foregroundColor(tint)
                    .frame(width: 16)
                VStack(alignment: .leading, spacing: 1) {
                    Text((file.path as NSString).lastPathComponent)
                        .font(.system(size: 14))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    if !dir.isEmpty {
                        Text(dir)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundColor(.secondary)
                            .lineLimit(1)
                            .truncationMode(.head)
                            .environment(\.layoutDirection, .leftToRight)
                    }
                }
                Spacer()
                Button {
                    fileToDiscard = file
                } label: {
                    Image(systemName: "arrow.uturn.backward.circle")
                        .font(.system(size: 15))
                        .foregroundColor(.red.opacity(0.8))
                        .flipsForRightToLeftLayoutDirection(true)
                }
                .buttonStyle(.plain)
                .disabled(isMutatingGit)
            }
        }
        .buttonStyle(.plain)
    }

    // MARK: - 提交完成

    private func committedView(_ result: GitCommitResponse, state: GitSheetState) -> some View {
        let line = committedSummary(result)
        return VStack(spacing: 14) {
            notice(line, icon: "checkmark.circle.fill", tint: .green)
            if let err = result.pushError ?? state.actionError {
                notice(String(localized: "推送失败：\(err)"), icon: "exclamationmark.triangle.fill", tint: .orange)
                Button {
                    viewModel.retryGitPush()
                } label: {
                    Text(state.isWorking ? String(localized: "推送中...") : String(localized: "重试推送"))
                }
                .mgyGlassButtonStyle()
                .disabled(state.isWorking)
            }
            Button("完成") { dismiss() }
                .mgyGlassButtonStyle()
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func committedSummary(_ result: GitCommitResponse) -> String {
        var line = String(localized: "已提交")
        if let id = result.commitId, !id.isEmpty { line += " \(id)" }
        if result.pushed { line += String(localized: "，已推送") }
        return line
    }

    private func notice(_ text: String, icon: String, tint: Color) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon).foregroundColor(tint)
            Text(text).font(.system(size: 14)).foregroundColor(.secondary)
        }
        .padding(.vertical, 4)
    }
}
