import SwiftUI
import UIKit

// MARK: - 5. ArtifactSnapshotsSheet (Artifact Version History)

public struct ArtifactSnapshotsSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    public let snapshots: [ArtifactSnapshotItem]
    public let onSelectSnapshot: (ArtifactSnapshotItem) -> Void

    @State private var selectedIndex: Int = 0

    public init(snapshots: [ArtifactSnapshotItem], onSelectSnapshot: @escaping (ArtifactSnapshotItem) -> Void) {
        self.snapshots = snapshots
        self.onSelectSnapshot = onSelectSnapshot
        _selectedIndex = State(initialValue: max(0, snapshots.count - 1))
    }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 8) {
                        ForEach(Array(snapshots.enumerated()), id: \.element.id) { idx, snap in
                            let isSelected = idx == selectedIndex
                            Button {
                                selectedIndex = idx
                            } label: {
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("v\(snap.index)")
                                        .font(.system(size: 12.5, weight: .bold, design: .monospaced))
                                    if let ts = snap.lastEdited, !ts.isEmpty {
                                        Text(String(ts.prefix(16)).replacingOccurrences(of: "T", with: " "))
                                            .font(.system(size: 10))
                                            .foregroundColor(isSelected ? .white.opacity(0.85) : .secondary)
                                    }
                                }
                                .padding(.horizontal, 10)
                                .padding(.vertical, 6)
                                .background(isSelected ? Color.indigo : Color(uiColor: .secondarySystemBackground))
                                .foregroundColor(isSelected ? .white : .primary)
                                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                            }
                            .buttonStyle(.plain)
                        }
                    }
                    .padding(.horizontal, 14)
                    .padding(.vertical, 10)
                }
                Divider()
                if snapshots.indices.contains(selectedIndex) {
                    let snap = snapshots[selectedIndex]
                    GeometryReader { geometry in
                        let viewportWidth = geometry.size.width
                        let isWideLayout = horizontalSizeClass == .regular || viewportWidth >= 640
                        let horizontalPadding: CGFloat = isWideLayout ? 24 : 16
                        let resolvedContentWidth: CGFloat? = viewportWidth > 0
                            ? (isWideLayout ? min(viewportWidth, chatReadableMaxWidth) : viewportWidth)
                            : nil
                        let availableMarkdownWidth: CGFloat? = resolvedContentWidth.map {
                            max($0 - horizontalPadding * 2, 160)
                        }

                        ScrollView(.vertical, showsIndicators: true) {
                            VStack(alignment: .leading, spacing: 10) {
                                if let summary = snap.summary, !summary.isEmpty {
                                    Text(summary)
                                        .font(.system(size: 12.5))
                                        .foregroundColor(.secondary)
                                        .padding(10)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .background(Color(uiColor: .secondarySystemBackground))
                                        .clipShape(RoundedRectangle(cornerRadius: 8))
                                }
                                MarkdownContentView(content: snap.content)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                            }
                            .padding(.horizontal, horizontalPadding)
                            .padding(.vertical, 16)
                            .environment(\.markdownAvailableWidth, availableMarkdownWidth)
                            .frame(width: resolvedContentWidth, alignment: .leading)
                            .frame(maxWidth: .infinity, alignment: .center)
                        }
                        .scrollBounceBehavior(.basedOnSize, axes: .horizontal)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                    }
                }
            }
            .navigationTitle("历史版本 (\(snapshots.count))")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("关闭") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if snapshots.indices.contains(selectedIndex) {
                        Button("预览此版本") {
                            onSelectSnapshot(snapshots[selectedIndex])
                            dismiss()
                        }
                        .fontWeight(.semibold)
                    }
                }
            }
        }
    }
}

// MARK: - 6. RemoteSSHSectionView (Embedded inside NewConversationSheet)

public struct RemoteSSHSectionView: View {
    public let onConnectedChanged: () -> Void

    @State private var remotes: [RemoteHostDescriptor] = []
    @State private var connectedIds: Set<String> = []
    @State private var activeJob: RemoteConnectJob? = nil
    @State private var pollTask: Task<Void, Never>? = nil
    @State private var promptInput: String = ""
    @State private var showAddRemoteSheet: Bool = false
    @State private var newName: String = ""
    @State private var newHost: String = ""
    @State private var newUser: String = ""
    @State private var newPort: String = "22"
    @State private var isLoading: Bool = false
    @State private var sshRemotesSupported: Bool = GatewayCompatStore.shared.isAvailable(GatewayFeature.remotes)
    @State private var feedbackError: String? = nil
    @State private var remoteSkills: [RemoteSkillCandidate] = []
    @State private var remoteSkillsSupported: Bool = false
    @State private var remotePlugins: [RemotePluginItem] = []
    @State private var remotePluginsSupported: Bool = false
    @State private var remoteActionStatus: String? = nil

    public init(onConnectedChanged: @escaping () -> Void) {
        self.onConnectedChanged = onConnectedChanged
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }
    private var shouldShowSSHRemotes: Bool {
        sshRemotesSupported && GatewayCompatStore.shared.isAvailable(GatewayFeature.remotes)
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            if shouldShowSSHRemotes {
                HStack {
                    Label("SSH 远端主机", systemImage: "server.rack")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.secondary)
                    Spacer()
                    Button {
                        showAddRemoteSheet = true
                    } label: {
                        Label("添加", systemImage: "plus")
                            .font(.system(size: 12, weight: .medium))
                    }
                    .buttonStyle(.borderless)
                }
                .padding(.top, 8)
            }

            if let err = feedbackError {
                Text(err)
                    .font(.system(size: 12))
                    .foregroundColor(.orange)
            }

            if shouldShowSSHRemotes {
                if let job = activeJob, job.done != true {
                    HStack(spacing: 8) {
                        ProgressView().scaleEffect(0.8)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(job.name ?? "SSH").font(.system(size: 13, weight: .semibold))
                            Text(job.message ?? String(localized: "正在连接..."))
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                        }
                        Spacer()
                    }
                    .padding(10)
                    .background(Color.indigo.opacity(0.08))
                    .clipShape(RoundedRectangle(cornerRadius: 10))
                }

                if remotes.isEmpty && !isLoading {
                    Text("未发现 ~/.ssh/config 或已保存的远端主机，点击右上角「添加」即可配置。")
                        .font(.system(size: 12))
                        .foregroundColor(.secondary)
                        .padding(.vertical, 4)
                } else {
                    ForEach(remotes) { remote in
                        let isConn = isRemoteConnected(remote)
                        HStack(spacing: 10) {
                            Image(systemName: isConn ? "checkmark.circle.fill" : "terminal")
                                .foregroundColor(isConn ? .green : .indigo)
                                .font(.system(size: 15))
                            VStack(alignment: .leading, spacing: 2) {
                                Text(remote.displayName)
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                if !remote.hostSummary.isEmpty {
                                    Text(remote.hostSummary)
                                        .font(.system(size: 11.5, design: .monospaced))
                                        .foregroundColor(.secondary)
                                        .lineLimit(1)
                                }
                            }
                            Spacer()
                            if isConn {
                                Button("断开") {
                                    disconnect(remote)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                                .tint(.orange)
                            } else {
                                Button("连接") {
                                    connect(remote)
                                }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.mini)
                                .tint(.indigo)
                                .disabled(activeJob?.done == false)
                            }
                        }
                        .padding(10)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                    }
                }
            }

            if remoteSkillsSupported && !remoteSkills.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Label("上传本地 Skill 到云端", systemImage: "icloud.and.arrow.up")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.secondary)
                        .padding(.top, 6)
                    ForEach(remoteSkills.prefix(8)) { sk in
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(sk.name)
                                    .font(.system(size: 13, weight: .medium))
                                Text(sk.scope)
                                    .font(.system(size: 11, design: .monospaced))
                                    .foregroundColor(.secondary)
                            }
                            Spacer()
                            Button("上传") {
                                uploadSkill(sk)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                            .tint(.indigo)
                        }
                        .padding(8)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                }
            }

            if remotePluginsSupported && !remotePlugins.isEmpty {
                VStack(alignment: .leading, spacing: 6) {
                    Label("云端默认插件", systemImage: "puzzlepiece.extension")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.secondary)
                        .padding(.top, 6)
                    ForEach(remotePlugins) { pl in
                        let isDef = pl.isDefault == true
                        HStack {
                            Text(pl.resolvedTitle)
                                .font(.system(size: 13, weight: .medium))
                            if isDef {
                                Text("默认")
                                    .font(.caption2.weight(.semibold))
                                    .foregroundColor(.teal)
                                    .padding(.horizontal, 6)
                                    .padding(.vertical, 2)
                                    .background(Capsule().fill(Color.teal.opacity(0.14)))
                            }
                            Spacer()
                            Button(isDef ? String(localized: "取消默认") : String(localized: "设为默认")) {
                                toggleDefaultPlugin(pl, nextDefault: !isDef)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                            .tint(isDef ? .secondary : .indigo)
                        }
                        .padding(8)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                }
            }

            if let remoteActionStatus, !remoteActionStatus.isEmpty {
                Text(remoteActionStatus)
                    .font(.caption)
                    .foregroundColor(.teal)
            }
        }
        .task {
            if shouldShowSSHRemotes {
                await loadRemotes()
            }
            await loadCloudExtras()
        }
        .onDisappear { pollTask?.cancel() }
        .alert(
            activeJob?.prompt?.message ?? String(localized: "SSH 认证提示"),
            isPresented: Binding(
                get: { activeJob?.status == "prompt" && activeJob?.prompt != nil },
                set: { _ in }
            )
        ) {
            if activeJob?.prompt?.isSecret == true {
                SecureField("输入密码或密钥口令", text: $promptInput)
            } else {
                TextField("输入响应（如 yes）", text: $promptInput)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
            }
            Button("取消", role: .cancel) {
                promptInput = ""
                pollTask?.cancel()
                activeJob = nil
            }
            Button("提交") {
                submitPrompt()
            }
        }
        .sheet(isPresented: $showAddRemoteSheet) {
            NavigationStack {
                Form {
                    TextField("显示名称（如 gpu-box）", text: $newName)
                        .textInputAutocapitalization(.never)
                    TextField("主机地址（IP 或域名）", text: $newHost)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    TextField("用户名（可选）", text: $newUser)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                    TextField("端口（默认 22）", text: $newPort)
                        .keyboardType(.numberPad)
                }
                .navigationTitle("添加 SSH 主机")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .topBarLeading) {
                        Button("取消") { showAddRemoteSheet = false }
                    }
                    ToolbarItem(placement: .topBarTrailing) {
                        Button("保存") {
                            saveNewRemote()
                        }
                        .fontWeight(.semibold)
                        .disabled(newHost.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }
            }
            .presentationDetents([.medium])
        }
    }

    private func isRemoteConnected(_ remote: RemoteHostDescriptor) -> Bool {
        if let rid = remote.remoteId, !rid.isEmpty, connectedIds.contains(rid) { return true }
        if let raw = remote.effectiveMultiHopRaw, !raw.isEmpty, connectedIds.contains(raw) { return true }
        if let n = remote.name, !n.isEmpty, connectedIds.contains(n) { return true }
        return false
    }

    @MainActor
    private func loadRemotes() async {
        guard let gw = gatewayURL else { return }
        isLoading = true
        defer { isLoading = false }
        do {
            let resp = try await APIClient.shared.fetchRemotes(baseURL: gw)
            if resp.unsupported == true || resp.supported == false {
                sshRemotesSupported = false
                remotes = []
                connectedIds = []
                feedbackError = nil
                GatewayCompatStore.shared.markUnavailable(GatewayFeature.remotes)
                return
            }
            remotes = resp.remotes ?? []
            var set: Set<String> = []
            for c in resp.connected ?? [] {
                if let rid = c.remoteId, !rid.isEmpty { set.insert(rid) }
                if let raw = c.effectiveMultiHopRaw, !raw.isEmpty { set.insert(raw) }
                if let n = c.name, !n.isEmpty { set.insert(n) }
            }
            connectedIds = set
            if resp.ok == false, let err = resp.error, !err.isEmpty {
                feedbackError = err
            } else if let connErr = resp.connectedError, !connErr.isEmpty {
                feedbackError = connErr
            } else {
                feedbackError = nil
            }
        } catch {
            if !(error is CancellationError) {
                feedbackError = error.localizedDescription
            }
        }
    }

    private func connect(_ remote: RemoteHostDescriptor) {
        guard let gw = gatewayURL else { return }
        feedbackError = nil
        let hop = remote.remoteMultiHop?.hops?.first
        let host = hop?.host ?? remote.name ?? ""
        let user = hop?.user ?? ""
        let port = hop?.port ?? 22
        let multiHopRaw = remote.effectiveMultiHopRaw
        Task { @MainActor in
            do {
                let job = try await APIClient.shared.connectRemote(
                    name: remote.displayName,
                    host: host,
                    user: user,
                    port: port,
                    remoteMultiHop: multiHopRaw,
                    baseURL: gw
                )
                activeJob = job
                startPollingJob(job.jobId)
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    @MainActor
    private func startPollingJob(_ jobId: String) {
        pollTask?.cancel()
        pollTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 700_000_000)
                if Task.isCancelled { break }
                guard let gw = gatewayURL else { break }
                if let job = try? await APIClient.shared.fetchRemoteConnectStatus(jobId: jobId, baseURL: gw) {
                    activeJob = job
                    if job.done == true {
                        if job.status == "error" {
                            feedbackError = job.error ?? String(localized: "SSH 连接失败")
                        } else {
                            await loadRemotes()
                            onConnectedChanged()
                        }
                        break
                    }
                }
            }
        }
    }

    private func submitPrompt() {
        guard let gw = gatewayURL, let job = activeJob else { return }
        let answer = promptInput
        promptInput = ""
        Task { @MainActor in
            do {
                try await APIClient.shared.respondToRemotePrompt(jobId: job.jobId, remoteId: job.remoteId, response: answer, baseURL: gw)
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    private func disconnect(_ remote: RemoteHostDescriptor) {
        guard let gw = gatewayURL else { return }
        let rid = remote.remoteId ?? remote.name ?? ""
        guard !rid.isEmpty else { return }
        Task { @MainActor in
            do {
                try await APIClient.shared.disconnectRemote(remoteId: rid, baseURL: gw)
                await loadRemotes()
                onConnectedChanged()
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    private func saveNewRemote() {
        guard let gw = gatewayURL else { return }
        let host = newHost.trimmingCharacters(in: .whitespacesAndNewlines)
        let name = newName.trimmingCharacters(in: .whitespacesAndNewlines)
        let user = newUser.trimmingCharacters(in: .whitespacesAndNewlines)
        let port = Int(newPort.trimmingCharacters(in: .whitespacesAndNewlines)) ?? 22
        showAddRemoteSheet = false
        Task { @MainActor in
            do {
                try await APIClient.shared.saveRemote(name: name.isEmpty ? host : name, host: host, user: user, port: port, baseURL: gw)
                newName = ""; newHost = ""; newUser = ""; newPort = "22"
                await loadRemotes()
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    @MainActor
    private func loadCloudExtras() async {
        guard let gw = gatewayURL else { return }
        if let sk = try? await APIClient.shared.fetchRemoteSkills(baseURL: gw) {
            remoteSkillsSupported = (sk.supported ?? false) && (sk.unsupported != true)
            remoteSkills = sk.localSkills ?? []
        }
        if let pl = try? await APIClient.shared.fetchRemotePlugins(baseURL: gw) {
            remotePluginsSupported = (pl.supported ?? false) && (pl.unsupported != true)
            remotePlugins = pl.plugins ?? []
        }
    }

    private func uploadSkill(_ skill: RemoteSkillCandidate) {
        guard let gw = gatewayURL else { return }
        Task { @MainActor in
            do {
                let res = try await APIClient.shared.uploadRemoteSkill(skillPath: skill.path, name: skill.name, baseURL: gw)
                if res.unsupported == true {
                    remoteActionStatus = String(localized: "当前宿主机未启用云端 Skill 上传")
                } else {
                    remoteActionStatus = String(localized: "已上传技能到云端: \(skill.name)")
                }
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }

    private func toggleDefaultPlugin(_ plugin: RemotePluginItem, nextDefault: Bool) {
        guard let gw = gatewayURL, !plugin.resolvedPluginId.isEmpty else { return }
        Task { @MainActor in
            do {
                let res = try await APIClient.shared.setDefaultRemotePlugin(pluginId: plugin.resolvedPluginId, enabled: nextDefault, baseURL: gw)
                if res.unsupported == true {
                    remoteActionStatus = String(localized: "当前宿主机未启用云端插件管理")
                } else {
                    remoteActionStatus = String(localized: "已更新默认远程插件")
                    await loadCloudExtras()
                }
            } catch {
                feedbackError = error.localizedDescription
            }
        }
    }
}
