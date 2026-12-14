import SwiftUI
import UIKit

private func isRequestCancellation(_ error: Error) -> Bool {
    if error is CancellationError || Task.isCancelled {
        return true
    }
    if let urlErr = error as? URLError, urlErr.code == .cancelled {
        return true
    }
    let nsErr = error as NSError
    return nsErr.domain == NSURLErrorDomain && nsErr.code == NSURLErrorCancelled
}

// MARK: - 1. BrowserViewerSheet (Remote Live Browser Frame & Touch Takeover)

public struct BrowserViewerSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.scenePhase) private var scenePhase
    public let cascadeId: String?
    public let initialNavigateURL: String?

    @State private var tabs: [BrowserViewerTab] = []
    @State private var selectedTabId: String? = nil
    @State private var sessionId: String? = nil
    @State private var controlToken: String? = nil
    @State private var isControlling: Bool = false
    @State private var frameImage: UIImage? = nil
    @State private var frameWidthPx: Int = 1280
    @State private var frameHeightPx: Int = 800
    @State private var addressText: String = ""
    @State private var inputTextToSend: String = ""
    @State private var isLoading: Bool = true
    @State private var isBusyAction: Bool = false
    @State private var errorMessage: String? = nil
    @State private var statusBanner: String? = nil
    @State private var pollTask: Task<Void, Never>? = nil
    @State private var lastRenewAt: Date = .distantPast
    @State private var didInitialNavigate: Bool = false

    public init(cascadeId: String? = nil, initialNavigateURL: String? = nil) {
        self.cascadeId = cascadeId
        self.initialNavigateURL = initialNavigateURL
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                // Address & Navigation Bar
                HStack(spacing: 6) {
                    Button { sendNavAction("back") } label: {
                        Image(systemName: "chevron.left").flipsForRightToLeftLayoutDirection(true).font(.system(size: 14, weight: .semibold))
                    }
                    .disabled(!isControlling || isBusyAction)

                    Button { sendNavAction("forward") } label: {
                        Image(systemName: "chevron.right").flipsForRightToLeftLayoutDirection(true).font(.system(size: 14, weight: .semibold))
                    }
                    .disabled(!isControlling || isBusyAction)

                    Button { sendNavAction("reload") } label: {
                        Image(systemName: "arrow.clockwise").font(.system(size: 13, weight: .semibold))
                    }
                    .disabled(isBusyAction)

                    TextField("https://...", text: $addressText)
                        .font(.system(size: 12.5, design: .monospaced))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .submitLabel(.go)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 6)
                        .background(Color(uiColor: .secondarySystemBackground))
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                        .onSubmit {
                            let target = addressText.trimmingCharacters(in: .whitespacesAndNewlines)
                            if !target.isEmpty { navigateTo(target) }
                        }
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 8)

                // Tab Switcher (only if multiple tabs exist)
                if tabs.count > 1 {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(tabs) { tab in
                                let active = tab.tabId == selectedTabId
                                Button {
                                    Task { await switchToTab(tab.tabId) }
                                } label: {
                                    Text(tab.displayTitle)
                                        .font(.system(size: 11.5, weight: active ? .semibold : .regular))
                                        .lineLimit(1)
                                        .frame(maxWidth: 140)
                                        .padding(.horizontal, 10)
                                        .padding(.vertical, 5)
                                        .background(active ? Color.indigo.opacity(0.18) : Color(uiColor: .secondarySystemBackground))
                                        .foregroundColor(active ? .indigo : .primary)
                                        .clipShape(Capsule())
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 12)
                        .padding(.bottom, 6)
                    }
                }

                Divider()

                // Live Frame Canvas
                ZStack {
                    Color(uiColor: .systemGroupedBackground)
                    if let img = frameImage {
                        GeometryReader { geo in
                            let aspect = CGFloat(max(frameWidthPx, 1)) / CGFloat(max(frameHeightPx, 1))
                            let fitSize = fittedSize(container: geo.size, aspect: aspect)
                            let originX = (geo.size.width - fitSize.width) / 2
                            let originY = (geo.size.height - fitSize.height) / 2

                            Image(uiImage: img)
                                .resizable()
                                .aspectRatio(contentMode: .fit)
                                .frame(width: fitSize.width, height: fitSize.height)
                                .position(x: geo.size.width / 2, y: geo.size.height / 2)
                                .contentShape(Rectangle())
                                .gesture(
                                    SpatialTapGesture()
                                        .onEnded { value in
                                            guard isControlling else {
                                                statusBanner = String(localized: "请先点击右上角「接管」获取控制权")
                                                return
                                            }
                                            let relX = (value.location.x - originX) / max(fitSize.width, 1)
                                            let relY = (value.location.y - originY) / max(fitSize.height, 1)
                                            guard relX >= 0, relX <= 1, relY >= 0, relY <= 1 else { return }
                                            let px = Int((relX * CGFloat(frameWidthPx)).rounded())
                                            let py = Int((relY * CGFloat(frameHeightPx)).rounded())
                                            sendTap(x: px, y: py)
                                        }
                                )
                        }
                    } else if isLoading {
                        VStack(spacing: 10) {
                            ProgressView()
                            Text("正在连接宿主机浏览器画面...")
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                        }
                    } else if let err = errorMessage {
                        VStack(spacing: 10) {
                            Image(systemName: "safari")
                                .font(.system(size: 30))
                                .foregroundColor(.orange)
                            Text(err)
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 24)
                            Button("重试连接") {
                                Task { await bootstrapViewer() }
                            }
                            .buttonStyle(.bordered)
                        }
                    } else {
                        Text("暂无可用浏览器标签页")
                            .font(.system(size: 13.5))
                            .foregroundColor(.secondary)
                    }

                    if let banner = statusBanner {
                        VStack {
                            Spacer()
                            Text(banner)
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(.white)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 6)
                                .background(Color.black.opacity(0.72))
                                .clipShape(Capsule())
                                .padding(.bottom, 10)
                        }
                        .allowsHitTesting(false)
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)

                // Interactive Control Bar (Scroll + Paste/Type + Enter)
                if isControlling {
                    Divider()
                    VStack(spacing: 8) {
                        HStack(spacing: 8) {
                            TextField("输入文本 / 密码 / 验证码并发送...", text: $inputTextToSend)
                                .font(.system(size: 13))
                                .textInputAutocapitalization(.never)
                                .autocorrectionDisabled()
                                .padding(.horizontal, 10)
                                .padding(.vertical, 7)
                                .background(Color(uiColor: .secondarySystemBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                                .submitLabel(.send)
                                .onSubmit { sendTypedText() }

                            Button("输入") { sendTypedText() }
                                .buttonStyle(.borderedProminent)
                                .controlSize(.small)
                                .tint(.indigo)
                                .disabled(inputTextToSend.isEmpty || isBusyAction)
                        }
                        HStack(spacing: 8) {
                            Button { sendWheel(deltaY: -360) } label: {
                                Label("上滑", systemImage: "arrow.up")
                                    .font(.system(size: 11.5, weight: .medium))
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)

                            Button { sendWheel(deltaY: 360) } label: {
                                Label("下滑", systemImage: "arrow.down")
                                    .font(.system(size: 11.5, weight: .medium))
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)

                            Button { sendKey(key: "Enter", code: "Enter", keyCode: 13) } label: {
                                Text("回车")
                                    .font(.system(size: 11.5, weight: .medium))
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)

                            Button { sendKey(key: "Backspace", code: "Backspace", keyCode: 8) } label: {
                                Image(systemName: "delete.left")
                                    .font(.system(size: 11.5))
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)

                            Spacer()

                            if let img = frameImage {
                                Button {
                                    UIImageWriteToSavedPhotosAlbum(img, nil, nil, nil)
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    statusBanner = String(localized: "已保存浏览器图片到相册")
                                } label: {
                                    Label("保存图片", systemImage: "square.and.arrow.down")
                                        .font(.system(size: 11.5, weight: .medium))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                            }

                            Button { Task { await fetchFrameOnce() } } label: {
                                Label("刷新", systemImage: "camera.viewfinder")
                                    .font(.system(size: 11.5, weight: .medium))
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.mini)
                        }
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 8)
                    .background(Color(uiColor: .systemBackground))
                }
            }
            .navigationTitle("浏览器实时接管")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("关闭") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        Task {
                            if isControlling {
                                await releaseControl()
                            } else {
                                await acquireControl()
                            }
                        }
                    } label: {
                        Text(isControlling ? String(localized: "释放") : String(localized: "接管"))
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundColor(isControlling ? .orange : .indigo)
                    }
                    .disabled(isBusyAction || sessionId == nil)
                }
            }
        }
        .task {
            await bootstrapViewer()
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active {
                if sessionId != nil && pollTask == nil {
                    startPolling()
                }
            } else {
                pollTask?.cancel()
                pollTask = nil
            }
        }
        .onDisappear {
            pollTask?.cancel()
            pollTask = nil
            let sid = sessionId
            let tok = controlToken
            let cid = cascadeId
            let tid = selectedTabId
            if let gw = gatewayURL {
                Task.detached {
                    if let tok, !tok.isEmpty {
                        try? await APIClient.shared.releaseBrowserControl(cascadeId: cid, sessionId: sid, tabId: tid, controlToken: tok, baseURL: gw)
                    }
                    if let sid, !sid.isEmpty {
                        try? await APIClient.shared.closeBrowserView(sessionId: sid, baseURL: gw)
                    }
                }
            }
        }
    }

    private func fittedSize(container: CGSize, aspect: CGFloat) -> CGSize {
        guard container.width > 0, container.height > 0, aspect > 0 else { return container }
        let containerAspect = container.width / container.height
        if aspect > containerAspect {
            return CGSize(width: container.width, height: container.width / aspect)
        } else {
            return CGSize(width: container.height * aspect, height: container.height)
        }
    }

    @MainActor
    private func bootstrapViewer() async {
        guard let gw = gatewayURL else {
            errorMessage = String(localized: "未连接到网关")
            isLoading = false
            return
        }
        isLoading = true
        errorMessage = nil
        do {
            let tabsResp = try await APIClient.shared.fetchBrowserTabs(cascadeId: cascadeId, baseURL: gw)
            let list = tabsResp.tabs ?? []
            tabs = list
            let chosen = list.first(where: { $0.active == true }) ?? list.first
            selectedTabId = chosen?.tabId
            if let u = chosen?.url { addressText = u }
            if let w = chosen?.widthPx, w > 0 { frameWidthPx = w }
            if let h = chosen?.heightPx, h > 0 { frameHeightPx = h }

            let openResp = try await APIClient.shared.openBrowserView(cascadeId: cascadeId, tabId: selectedTabId, baseURL: gw)
            sessionId = openResp.sessionId
            if let tid = openResp.tab?.tabId, !tid.isEmpty { selectedTabId = tid }
            if let u = openResp.tab?.url, !u.isEmpty { addressText = u }
            lastRenewAt = Date()

            // If launched from OAuth hybrid flow with a target URL, take control and navigate automatically.
            if let initURL = initialNavigateURL, !initURL.isEmpty, !didInitialNavigate {
                didInitialNavigate = true
                await acquireControl()
                navigateTo(initURL)
            } else {
                await fetchFrameOnce()
            }
            isLoading = false
            startPolling()
        } catch {
            if isRequestCancellation(error) {
                isLoading = false
                return
            }
            errorMessage = error.localizedDescription
            isLoading = false
        }
    }

    @MainActor
    private func switchToTab(_ tabId: String) async {
        selectedTabId = tabId
        await fetchFrameOnce()
    }

    @MainActor
    private func startPolling() {
        pollTask?.cancel()
        guard scenePhase == .active else {
            pollTask = nil
            return
        }
        pollTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 750_000_000)
                if Task.isCancelled { break }
                if let sid = sessionId, let gw = gatewayURL, Date().timeIntervalSince(lastRenewAt) > 25 {
                    try? await APIClient.shared.renewBrowserView(sessionId: sid, baseURL: gw)
                    lastRenewAt = Date()
                }
                await fetchFrameOnce()
            }
        }
    }

    @MainActor
    private func fetchFrameOnce() async {
        guard let gw = gatewayURL else { return }
        do {
            let resp = try await APIClient.shared.readBrowserFrame(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                maxWidthPx: 960,
                maxHeightPx: 1440,
                baseURL: gw
            )
            if let w = resp.tab?.widthPx ?? resp.widthPx, w > 0 { frameWidthPx = w }
            if let h = resp.tab?.heightPx ?? resp.heightPx, h > 0 { frameHeightPx = h }
            if let u = resp.tab?.url, !u.isEmpty { addressText = u }
            if let b64 = resp.imageData, !b64.isEmpty {
                let decoded: UIImage? = await Task.detached(priority: .userInitiated) {
                    guard let data = Data(base64Encoded: b64), let raw = UIImage(data: data) else {
                        return nil
                    }
                    return raw.preparingForDisplay() ?? raw
                }.value
                guard !Task.isCancelled else { return }
                if let img = decoded {
                    frameImage = img
                    errorMessage = nil
                }
            }
        } catch {
            if isRequestCancellation(error) { return }
            if frameImage == nil {
                errorMessage = error.localizedDescription
            }
        }
    }

    @MainActor
    private func acquireControl() async {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        defer { isBusyAction = false }
        do {
            let resp = try await APIClient.shared.takeBrowserControl(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                baseURL: gw
            )
            controlToken = resp.controlToken
            isControlling = true
            flashStatus(String(localized: "已接管控制权，轻触画面即可点击"))
        } catch {
            flashStatus(error.localizedDescription)
        }
    }

    @MainActor
    private func releaseControl() async {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        defer { isBusyAction = false }
        try? await APIClient.shared.releaseBrowserControl(
            cascadeId: cascadeId,
            sessionId: sessionId,
            tabId: selectedTabId,
            controlToken: controlToken,
            baseURL: gw
        )
        controlToken = nil
        isControlling = false
        flashStatus(String(localized: "已交还浏览器控制权"))
    }

    private func sendNavAction(_ action: String) {
        guard let gw = gatewayURL else { return }
        isBusyAction = true
        Task { @MainActor in
            defer { isBusyAction = false }
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: action,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 250_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func navigateTo(_ rawURL: String) {
        guard let gw = gatewayURL else { return }
        let target = rawURL.contains("://") ? rawURL : "https://\(rawURL)"
        addressText = target
        isBusyAction = true
        Task { @MainActor in
            defer { isBusyAction = false }
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: "navigate",
                    url: target,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 350_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func sendTap(x: Int, y: Int) {
        guard let gw = gatewayURL else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let events: [[String: JSONValue]] = [
            ["kind": .string("pointer_down"), "x": .int(x), "y": .int(y), "buttons": .int(1), "clickCount": .int(1)],
            ["kind": .string("pointer_up"), "x": .int(x), "y": .int(y), "buttons": .int(0), "clickCount": .int(1)]
        ]
        Task { @MainActor in
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: cascadeId,
                    sessionId: sessionId,
                    tabId: selectedTabId,
                    controlToken: controlToken,
                    action: "input_event",
                    inputEvents: events,
                    baseURL: gw
                )
                try? await Task.sleep(nanoseconds: 200_000_000)
                await fetchFrameOnce()
            } catch {
                flashStatus(error.localizedDescription)
            }
        }
    }

    private func sendWheel(deltaY: Int) {
        guard let gw = gatewayURL else { return }
        let ev: [String: JSONValue] = [
            "kind": .string("wheel"),
            "x": .int(frameWidthPx / 2),
            "y": .int(frameHeightPx / 2),
            "deltaX": .int(0),
            "deltaY": .int(deltaY)
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvent: ev,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 180_000_000)
            await fetchFrameOnce()
        }
    }

    private func sendTypedText() {
        guard let gw = gatewayURL else { return }
        let text = inputTextToSend
        guard !text.isEmpty else { return }
        inputTextToSend = ""
        let ev: [String: JSONValue] = [
            "kind": .string("paste"),
            "text": .string(text)
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvent: ev,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 200_000_000)
            await fetchFrameOnce()
        }
    }

    private func sendKey(key: String, code: String, keyCode: Int) {
        guard let gw = gatewayURL else { return }
        let events: [[String: JSONValue]] = [
            ["kind": .string("key_down"), "key": .string(key), "code": .string(code), "keyCode": .int(keyCode)],
            ["kind": .string("key_up"), "key": .string(key), "code": .string(code), "keyCode": .int(keyCode)]
        ]
        Task { @MainActor in
            _ = try? await APIClient.shared.controlBrowserTab(
                cascadeId: cascadeId,
                sessionId: sessionId,
                tabId: selectedTabId,
                controlToken: controlToken,
                action: "input_event",
                inputEvents: events,
                baseURL: gw
            )
            try? await Task.sleep(nanoseconds: 200_000_000)
            await fetchFrameOnce()
        }
    }

    @MainActor
    private func flashStatus(_ msg: String) {
        statusBanner = msg
        Task { @MainActor in
            try? await Task.sleep(nanoseconds: 2_500_000_000)
            if statusBanner == msg { statusBanner = nil }
        }
    }
}

// MARK: - 2. OAuthHybridSheet (Plugin Auth & MCP OAuth Loopback/External Closure)

public struct OAuthHybridSheet: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.openURL) private var openURL

    public let title: String
    public let authUrl: String
    public let isLoopbackCallback: Bool
    public let mcpServerName: String?
    public let onCompleted: () -> Void

    @State private var callbackURLInput: String = ""
    @State private var authCodeInput: String = ""
    @State private var isSubmitting: Bool = false
    @State private var feedbackMessage: String? = nil
    @State private var isErrorFeedback: Bool = false
    @State private var showBrowserViewer: Bool = false

    public init(
        title: String,
        authUrl: String,
        isLoopbackCallback: Bool,
        mcpServerName: String? = nil,
        onCompleted: @escaping () -> Void
    ) {
        self.title = title
        self.authUrl = authUrl
        self.isLoopbackCallback = isLoopbackCallback
        self.mcpServerName = mcpServerName
        self.onCompleted = onCompleted
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        NavigationStack {
            List {
                Section(header: Text("授权对象")) {
                    HStack {
                        Text(title).font(.system(size: 15, weight: .semibold))
                        Spacer()
                        if isLoopbackCallback {
                            Text("本机回环回调")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundColor(.orange)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 2)
                                .background(Color.orange.opacity(0.14))
                                .clipShape(Capsule())
                        }
                    }
                    Text(authUrl)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundColor(.secondary)
                        .lineLimit(3)
                        .textSelection(.enabled)
                }

                Section(
                    header: Text("推荐授权方式"),
                    footer: Text(isLoopbackCallback
                        ? String(localized: "此授权回调指向电脑端 127.0.0.1，推荐直接在电脑内置浏览器中接管登录；也可先在手机浏览器完成登录，再将最后跳转失败的 http://127.0.0.1 链接粘贴到下方转发回电脑端。")
                        : String(localized: "点击下方按钮在系统浏览器完成授权后返回刷新状态即可。"))
                ) {
                    if isLoopbackCallback {
                        Button {
                            showBrowserViewer = true
                        } label: {
                            Label("在电脑浏览器中接管登录（推荐）", systemImage: "safari.fill")
                                .font(.system(size: 14.5, weight: .semibold))
                                .foregroundColor(.indigo)
                        }
                    }

                    Button {
                        if let u = URL(string: authUrl.trimmingCharacters(in: .whitespacesAndNewlines)),
                           let scheme = u.scheme?.lowercased(),
                           (scheme == "http" || scheme == "https"),
                           let host = u.host, !host.isEmpty {
                            openURL(u)
                        }
                    } label: {
                        Label("在手机浏览器中打开授权页", systemImage: "arrow.up.right.square")
                            .font(.system(size: 14))
                    }

                    Button {
                        UIPasteboard.general.string = authUrl
                        feedbackMessage = String(localized: "已复制授权链接")
                        isErrorFeedback = false
                    } label: {
                        Label("复制授权链接", systemImage: "doc.on.doc")
                            .font(.system(size: 14))
                    }
                }

                if isLoopbackCallback {
                    Section(header: Text("兜底：粘贴本机回调链接转发")) {
                        TextField("粘贴 http://127.0.0.1:... 完整回调链接", text: $callbackURLInput)
                            .font(.system(size: 12.5, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                        Button {
                            submitCallbackForward()
                        } label: {
                            if isSubmitting {
                                ProgressView()
                            } else {
                                Text("转发至电脑端完成授权")
                                    .font(.system(size: 14, weight: .semibold))
                            }
                        }
                        .disabled(isSubmitting || callbackURLInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }

                if let srv = mcpServerName, !srv.isEmpty {
                    Section(header: Text("或提交授权码")) {
                        TextField("粘贴授权码...", text: $authCodeInput)
                            .font(.system(size: 12.5, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                        Button {
                            submitMcpAuthCode(serverName: srv)
                        } label: {
                            Text("提交授权码")
                                .font(.system(size: 14, weight: .semibold))
                        }
                        .disabled(isSubmitting || authCodeInput.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                    }
                }

                if let fb = feedbackMessage {
                    Section {
                        Text(fb)
                            .font(.system(size: 13))
                            .foregroundColor(isErrorFeedback ? .red : .green)
                    }
                }
            }
            .navigationTitle("账号授权")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("完成") {
                        onCompleted()
                        dismiss()
                    }
                }
            }
        }
        .sheet(isPresented: $showBrowserViewer, onDismiss: { onCompleted() }) {
            BrowserViewerSheet(cascadeId: nil, initialNavigateURL: authUrl)
        }
    }

    private func submitCallbackForward() {
        guard let gw = gatewayURL else { return }
        let raw = callbackURLInput.trimmingCharacters(in: .whitespacesAndNewlines)
        isSubmitting = true
        feedbackMessage = nil
        Task { @MainActor in
            defer { isSubmitting = false }
            do {
                let resp = try await APIClient.shared.forwardLoopbackOAuthCallback(callbackUrl: raw, baseURL: gw)
                feedbackMessage = resp.message ?? String(localized: "已转发回调至电脑端")
                isErrorFeedback = false
                onCompleted()
            } catch {
                feedbackMessage = error.localizedDescription
                isErrorFeedback = true
            }
        }
    }

    private func submitMcpAuthCode(serverName: String) {
        guard let gw = gatewayURL else { return }
        let code = authCodeInput.trimmingCharacters(in: .whitespacesAndNewlines)
        isSubmitting = true
        feedbackMessage = nil
        Task { @MainActor in
            defer { isSubmitting = false }
            do {
                try await APIClient.shared.completeMcpOAuth(serverName: serverName, authorizationCode: code, baseURL: gw)
                feedbackMessage = String(localized: "MCP OAuth 授权已完成")
                isErrorFeedback = false
                onCompleted()
            } catch {
                feedbackMessage = error.localizedDescription
                isErrorFeedback = true
            }
        }
    }
}

// MARK: - 3. DesktopUpdateSheet (Host Updates: Antigravity Desktop + mgy Gateway)

public struct DesktopUpdateSheet: View {
    @Environment(\.colorScheme) private var colorScheme
    public let targetProfileId: String?
    public let initialStatus: DesktopUpdateStatus?
    public let initialGatewayStatus: GatewaySelfUpdateStatus?
    public let onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)?

    @State private var status: DesktopUpdateStatus?
    @State private var changelogMarkdown: String = ""
    @State private var isLoading: Bool = true
    @State private var isApplyingDesktop: Bool = false
    @State private var showConfirmDesktopApply: Bool = false
    @State private var desktopMessageText: String? = nil
    @State private var desktopErrorText: String? = nil

    @State private var gatewayStatus: GatewaySelfUpdateStatus?
    @State private var selectedGatewayChannel: String
    @State private var loadedGatewayChannel: String?
    @State private var isApplyingGateway: Bool = false
    @State private var isWaitingGatewayReconnect: Bool = false
    @State private var showConfirmGatewayApply: Bool = false
    @State private var gatewayMessageText: String? = nil
    @State private var gatewayErrorText: String? = nil
    @State private var gatewayUnsupported: Bool = false
    @State private var copiedUpgradeCommand: Bool = false
    @State private var loadTask: Task<Void, Never>? = nil
    @State private var loadGeneration: UInt64 = 0
    @State private var isForcedLoadInFlight: Bool = false
    @State private var inFlightGatewayChannel: String? = nil
    @State private var gatewayPollTask: Task<Void, Never>? = nil
    @State private var pinnedBaseURL: URL? = nil
    @State private var targetHostName: String
    @State private var versionGuard = GatewayVersionGuard.shared

    public init(
        targetProfileId: String? = nil,
        initialStatus: DesktopUpdateStatus? = nil,
        initialGatewayStatus: GatewaySelfUpdateStatus? = nil,
        onStatusUpdated: ((DesktopUpdateStatus?, GatewaySelfUpdateStatus?) -> Void)? = nil
    ) {
        let resolvedTargetId = targetProfileId ?? GatewayProfileStore.shared.activeProfileId
        self.targetProfileId = resolvedTargetId
        self.initialStatus = initialStatus
        self.initialGatewayStatus = initialGatewayStatus
        self.onStatusUpdated = onStatusUpdated
        _status = State(initialValue: initialStatus)
        _gatewayStatus = State(initialValue: initialGatewayStatus)
        let resolvedName = resolvedTargetId.flatMap {
            GatewayProfileStore.shared.profile(for: $0)?.resolvedDisplayName
        } ?? AppSettings.shared.gatewayPlatformDisplayName
        _targetHostName = State(initialValue: resolvedName)
        let defaultCh = GatewayVersionGuard.shared.effectivePreferredGatewayChannel(
            initialChannel: initialGatewayStatus?.channel,
            gatewayVersion: initialGatewayStatus?.currentVersion
        )
        _selectedGatewayChannel = State(initialValue: defaultCh)
        _loadedGatewayChannel = State(initialValue: initialGatewayStatus?.channel)
    }

    private var isMultiGateway: Bool {
        GatewayProfileStore.shared.hasMultipleGateways
    }

    private var isTargetStillActive: Bool {
        guard let pid = targetProfileId else { return true }
        return GatewayProfileStore.shared.activeProfileId == pid
    }

    private var resolvedTargetHostName: String {
        if let pid = targetProfileId,
           let profile = GatewayProfileStore.shared.profile(for: pid) {
            return profile.resolvedDisplayName
        }
        return targetHostName
    }

    private func resolveTargetContext() -> GatewayRequestContext? {
        guard let pid = targetProfileId else { return nil }
        return GatewayProfileStore.shared.requestContext(for: pid)
    }

    private func candidateTargetURLs(context: GatewayRequestContext?) -> [URL] {
        let isCellular = !NetworkStatus.shared.isDirectWifi
        let allowVpnLan = NetworkStatus.shared.isVpnActive
        var out: [URL] = []
        var seen = Set<String>()
        func appendIfSafe(_ url: URL?) {
            guard let url else { return }
            if let pid = targetProfileId,
               GatewayRuntimeState.shared.isOriginOwnedByOtherProfile(url, excludingProfileId: pid) {
                return
            }
            let key = url.absoluteString.trimmingCharacters(in: CharacterSet(charactersIn: "/")).lowercased()
            guard seen.insert(key).inserted else { return }
            out.append(url)
        }
        if let pinnedBaseURL {
            appendIfSafe(pinnedBaseURL)
        }
        if isTargetStillActive {
            appendIfSafe(AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL)
        }
        if let context {
            for candidate in context.candidateURLs(isCellular: isCellular, allowVpnLan: allowVpnLan) {
                appendIfSafe(candidate)
            }
        }
        return out
    }

    @MainActor
    private func resolveVerifiedTargetEndpoint(
        requireIdentityCheck: Bool = false
    ) async throws -> (baseURL: URL, context: GatewayRequestContext?) {
        if let pid = targetProfileId, GatewayProfileStore.shared.profile(for: pid) == nil {
            throw APIError.networkError(String(localized: "目标主机已被移除，请返回后重新选择"))
        }
        let context = resolveTargetContext()
        let candidates = candidateTargetURLs(context: context)
        guard let firstCandidate = candidates.first else {
            throw APIError.networkError(String(localized: "无法解析目标主机连接地址"))
        }

        // Single-gateway / Demo mode: direct resolution without extra /healthz probe overhead,
        // preserving full active-transport E2EE retry & relay auto-migration.
        guard GatewayProfileStore.shared.hasMultipleGateways,
              let pid = targetProfileId,
              let context else {
            pinnedBaseURL = firstCandidate
            return (firstCandidate, nil)
        }

        let expectedGwId = context.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines)
        var sawIdentityMismatch = false
        var firstReachableWithoutId: URL? = nil
        for cand in candidates {
            if !requireIdentityCheck,
               let pinned = pinnedBaseURL,
               APIClient.isSameGatewayHost(cand, gateway: pinned) {
                return (pinned, context)
            }
            let probe = await ConnectionManager.testSingleEndpoint(
                urlString: cand.absoluteString,
                timeout: NetworkTransport.isLanOnlyHost(cand.host ?? "") ? 1.5 : 3.5,
                expectedGatewayId: expectedGwId,
                excludingProfileId: pid
            )
            if probe.isReachable {
                if let probedGwId = probe.gatewayId?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !probedGwId.isEmpty {
                    if let exp = expectedGwId, !exp.isEmpty, probedGwId != exp {
                        sawIdentityMismatch = true
                        continue
                    }
                    if GatewayRuntimeState.shared.isGatewayIdOwnedByOtherProfile(probedGwId, excludingProfileId: pid) {
                        sawIdentityMismatch = true
                        continue
                    }
                    pinnedBaseURL = cand
                    return (cand, context)
                } else if firstReachableWithoutId == nil {
                    firstReachableWithoutId = cand
                }
            } else if probe.errorMessage == String(localized: "网关身份不匹配") {
                sawIdentityMismatch = true
            }
        }
        if let fallback = firstReachableWithoutId {
            pinnedBaseURL = fallback
            return (fallback, context)
        }
        if sawIdentityMismatch {
            throw APIError.networkError(String(localized: "目标主机地址与网关身份不匹配，已阻止误发升级指令"))
        }
        return (firstCandidate, context)
    }

    private var desktopCurrentVersionDisplay: String {
        if let cur = status?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        return desktopErrorText != nil ? String(localized: "未连接") : String(localized: "未知")
    }

    private var desktopLatestVersionDisplay: String? {
        guard let latest = status?.latestVersion, !latest.isEmpty else { return nil }
        return "v\(latest)"
    }

    private var gatewayCurrentVersionDisplay: String {
        if let cur = gatewayStatus?.currentVersion, !cur.isEmpty {
            return "v\(cur)"
        }
        if isTargetStillActive, let cached = versionGuard.lastKnownGatewayVersion, !cached.isEmpty {
            return "v\(cached)"
        }
        return String(localized: "未知")
    }

    private var gatewayStatusMatchesSelectedChannel: Bool {
        gatewayStatus != nil && loadedGatewayChannel == selectedGatewayChannel
    }

    private var matchedGatewayStatus: GatewaySelfUpdateStatus? {
        gatewayStatusMatchesSelectedChannel ? gatewayStatus : nil
    }

    private var gatewayHasMatchedUpdate: Bool {
        matchedGatewayStatus?.hasUpdate == true
    }

    private var gatewayLatestVersionDisplay: String? {
        guard let latest = matchedGatewayStatus?.latestVersion,
              !latest.isEmpty else {
            return nil
        }
        return "v\(latest)"
    }

    private var isGatewayBehindClient: Bool {
        let gwVer = gatewayStatus?.currentVersion ?? (isTargetStillActive ? versionGuard.lastKnownGatewayVersion : nil) ?? ""
        let clientVer = versionGuard.clientReleaseVersion
        let rawBehind = GatewayVersionGuard.isGatewayBehindClient(
            gatewayVersion: gwVer,
            clientVersion: clientVer
        )
        guard rawBehind else { return false }
        guard GatewayVersionGuard.isSameCorePrereleaseBehind(
            gatewayVersion: gwVer,
            clientVersion: clientVer
        ) else {
            return true
        }
        let knownBehind: Bool = {
            guard isTargetStillActive, let m = versionGuard.activeMismatch else { return false }
            return GatewayVersionGuard.normalizeVersion(m.gatewayVersion) == GatewayVersionGuard.normalizeVersion(gwVer)
                && GatewayVersionGuard.normalizeVersion(m.clientVersion) == GatewayVersionGuard.normalizeVersion(clientVer)
        }()
        if let matched = matchedGatewayStatus {
            return !GatewayVersionGuard.isSameCorePrereleaseSatisfied(
                gatewayStatus: matched,
                gatewayVersion: gwVer,
                clientVersion: clientVer,
                knownPrereleaseBehind: knownBehind
            )
        }
        if isLoading {
            return knownBehind
        }
        return true
    }

    private var isLegacyBetaChannelUnsupported: Bool {
        !isLoading
            && selectedGatewayChannel == "beta"
            && loadedGatewayChannel == "beta"
            && isGatewayBehindClient
            && matchedGatewayStatus != nil
            && matchedGatewayStatus?.channel != "beta"
            && !gatewayHasMatchedUpdate
    }

    private var shouldShowAgentFallback: Bool {
        guard !isGatewayBusy else { return false }
        if gatewayUnsupported { return true }
        if let err = gatewayErrorText, !err.isEmpty { return true }
        if let checkErr = matchedGatewayStatus?.checkError, !checkErr.isEmpty { return true }
        if gatewayHasMatchedUpdate && matchedGatewayStatus?.canSelfUpdate != true { return true }
        if isLegacyBetaChannelUnsupported { return true }
        return false
    }

    private var isGatewayBusy: Bool {
        isApplyingGateway || isWaitingGatewayReconnect || (gatewayStatus?.isInProgress == true)
    }

    private var anyHasUpdate: Bool {
        (status?.hasUpdate == true) || gatewayHasMatchedUpdate || isGatewayBehindClient
    }

    private var hasAnyLoadedData: Bool {
        status != nil || gatewayStatus != nil
    }

    private var bothFailed: Bool {
        !isLoading && !hasAnyLoadedData && (desktopErrorText != nil || gatewayErrorText != nil)
    }

    private var heroAccentColor: Color {
        if isLoading && !hasAnyLoadedData { return .secondary }
        if bothFailed { return .orange }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy { return .orange }
        if anyHasUpdate || isGatewayBusy { return .indigo }
        return .green
    }

    private var heroBadgeSymbol: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return "exclamationmark.circle.fill" }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate && !isGatewayBusy { return "exclamationmark.triangle.fill" }
        if anyHasUpdate || isGatewayBusy { return "arrow.down.circle.fill" }
        if hasAnyLoadedData { return "checkmark.circle.fill" }
        return nil
    }

    private var heroTitle: String {
        if isLoading && !hasAnyLoadedData {
            return String(localized: "正在检查更新...")
        }
        if bothFailed {
            return String(localized: "检查更新失败")
        }
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关...")
        }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate {
            return String(localized: "网关版本落后于手机端")
        }
        if anyHasUpdate {
            return String(localized: "发现新版本")
        }
        return String(localized: "已是最新版本")
    }

    private var baseHeroSubtitle: String? {
        if isLoading && !hasAnyLoadedData { return nil }
        if bothFailed { return nil }
        if isWaitingGatewayReconnect {
            return String(localized: "mgy 网关正在重启并恢复连接，请稍候")
        }
        if isGatewayBehindClient && !gatewayHasMatchedUpdate {
            return String(localized: "手机端 \(versionGuard.clientVersionDisplay) 高于当前网关 \(gatewayCurrentVersionDisplay)，版本不匹配可能导致部分新功能缺失或异常")
        }
        let dUp = status?.hasUpdate == true
        let gUp = gatewayHasMatchedUpdate
        if dUp && gUp {
            return String(localized: "Antigravity 桌面端与 mgy 网关均有新版本")
        }
        if dUp {
            if let latest = desktopLatestVersionDisplay {
                return String(localized: "桌面端可升级至 \(latest)")
            }
            return String(localized: "检测到可用的桌面端新版本")
        }
        if gUp {
            if let latest = gatewayLatestVersionDisplay {
                return String(localized: "mgy 网关可升级至 \(latest)")
            }
            return String(localized: "检测到可用的 mgy 网关新版本")
        }
        if status != nil && gatewayStatus != nil {
            return String(localized: "宿主机 Antigravity 与 mgy 网关均已是最新版本")
        }
        if gatewayStatus != nil {
            return String(localized: "宿主机 mgy 网关已是最新版本")
        }
        if status != nil {
            return String(localized: "宿主机 Antigravity 已是最新版本")
        }
        return nil
    }

    private var heroSubtitle: String? {
        let base = baseHeroSubtitle
        guard isMultiGateway else { return base }
        let host = resolvedTargetHostName.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !host.isEmpty else { return base }
        if let base, !base.isEmpty {
            return "\(host) · \(base)"
        }
        return host
    }

    private var gatewayStageDisplayText: String {
        if isWaitingGatewayReconnect {
            return String(localized: "正在重启网关并自动重连...")
        }
        if let msg = gatewayStatus?.stageMessage, !msg.isEmpty {
            return msg
        }
        switch gatewayStatus?.state {
        case "checking":
            return String(localized: "正在检查 mgy 最新版本...")
        case "downloading":
            return String(localized: "正在下载 mgy 新版本...")
        case "verifying":
            return String(localized: "正在校验文件完整性...")
        case "replacing":
            return String(localized: "正在替换网关程序...")
        case "restarting":
            return String(localized: "正在重启网关并自动重连...")
        default:
            return String(localized: "正在更新 mgy 网关...")
        }
    }

    private var cardBorderColor: Color {
        Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.05)
    }

    private var shouldCenterVertically: Bool {
        changelogMarkdown.isEmpty && !anyHasUpdate && !isGatewayBusy
    }

    public var body: some View {
        GeometryReader { proxy in
            ScrollView {
                VStack(spacing: 0) {
                    if shouldCenterVertically {
                        Spacer(minLength: 16)
                    }

                    VStack(spacing: 22) {
                        statusHeroSection

                        if hasAnyLoadedData || !isLoading {
                            desktopSection
                            gatewaySection
                        }

                        if !changelogMarkdown.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                Text("桌面端更新日志")
                                    .font(.system(size: 13.5, weight: .semibold))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 4)
                                MarkdownContentView(content: changelogMarkdown)
                                    .padding(16)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(Color(uiColor: .secondarySystemGroupedBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                                            .stroke(cardBorderColor, lineWidth: 0.5)
                                    )
                            }
                        }
                    }
                    .frame(maxWidth: 520)

                    if shouldCenterVertically {
                        Spacer(minLength: 24)
                        Spacer(minLength: 16)
                    }
                }
                .padding(.horizontal, 20)
                .padding(.top, shouldCenterVertically ? 12 : 24)
                .padding(.bottom, 36)
                .frame(maxWidth: .infinity)
                .frame(minHeight: proxy.size.height)
                .animation(.easeInOut(duration: 0.22), value: shouldCenterVertically)
            }
            .refreshable {
                await runLoadAllUpdates(forceGatewayRefresh: true)
            }
        }
        .background(Color(uiColor: .systemGroupedBackground).ignoresSafeArea())
        .navigationTitle("宿主机更新")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            isMultiGateway && !resolvedTargetHostName.isEmpty
                ? String(localized: "确认更新并重启「\(resolvedTargetHostName)」的 Antigravity？")
                : String(localized: "确认更新并重启电脑端 Antigravity？"),
            isPresented: $showConfirmDesktopApply,
            titleVisibility: .visible
        ) {
            Button("确认更新并重启") {
                Task { await triggerApplyDesktopUpdate() }
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("电脑端将安装新版本并短暂停机重启，网关会自动重连。")
        }
        .confirmationDialog(
            isMultiGateway && !resolvedTargetHostName.isEmpty
                ? String(localized: "确认更新并重启「\(resolvedTargetHostName)」的 mgy 网关？")
                : String(localized: "确认更新并重启 mgy 网关？"),
            isPresented: $showConfirmGatewayApply,
            titleVisibility: .visible
        ) {
            Button("确认升级并重启") {
                Task { await triggerApplyGatewayUpdate() }
            }
            Button("取消", role: .cancel) {}
        } message: {
            if isMultiGateway && !resolvedTargetHostName.isEmpty {
                Text(String(localized: "「\(resolvedTargetHostName)」将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。"))
            } else {
                Text("电脑端将下载校验最新 mgy 网关并重启，期间手机会短暂断开并自动恢复连接。")
            }
        }
        .task {
            if status == nil, let initialStatus { status = initialStatus }
            if gatewayStatus == nil, let initialGatewayStatus {
                gatewayStatus = initialGatewayStatus
                if loadedGatewayChannel == nil {
                    loadedGatewayChannel = initialGatewayStatus.channel
                }
            }
            await runLoadAllUpdates(forceGatewayRefresh: false)
        }
        .onDisappear {
            loadTask?.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
            inFlightGatewayChannel = nil
            gatewayPollTask?.cancel()
            gatewayPollTask = nil
        }
    }

    private var statusHeroSection: some View {
        VStack(spacing: 16) {
            ZStack(alignment: .bottomTrailing) {
                ZStack {
                    Circle()
                        .fill(heroAccentColor.opacity(colorScheme == .dark ? 0.16 : 0.11))
                        .frame(width: 76, height: 76)
                    Circle()
                        .stroke(heroAccentColor.opacity(colorScheme == .dark ? 0.24 : 0.16), lineWidth: 1)
                        .frame(width: 76, height: 76)

                    if (isLoading && !hasAnyLoadedData) || isGatewayBusy {
                        ProgressView()
                            .controlSize(.regular)
                    } else {
                        Image(systemName: "desktopcomputer")
                            .font(.system(size: 30, weight: .medium))
                            .foregroundStyle(anyHasUpdate ? Color.indigo : Color.primary.opacity(0.88))
                    }
                }

                if let badgeSymbol = heroBadgeSymbol, !isGatewayBusy {
                    Image(systemName: badgeSymbol)
                        .font(.system(size: 21, weight: .semibold))
                        .symbolRenderingMode(.palette)
                        .foregroundStyle(.white, heroAccentColor)
                        .background(
                            Circle()
                                .fill(Color(uiColor: .systemGroupedBackground))
                                .frame(width: 25, height: 25)
                        )
                        .offset(x: 2, y: 2)
                }
            }

            VStack(spacing: 8) {
                Text(heroTitle)
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundColor(.primary)
                    .multilineTextAlignment(.center)

                if let subtitle = heroSubtitle {
                    Text(subtitle)
                        .font(.system(size: 14))
                        .foregroundColor(.secondary)
                        .multilineTextAlignment(.center)
                        .lineSpacing(3.5)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 12)
        }
        .frame(maxWidth: .infinity)
        .padding(.bottom, 4)
    }

    private var desktopSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "Antigravity 桌面端"),
                badgeText: status?.hasUpdate == true ? String(localized: "有新版") : nil
            )

            VStack(spacing: 0) {
                versionRow(
                    title: String(localized: "当前桌面端版本"),
                    value: desktopCurrentVersionDisplay,
                    valueColor: status != nil ? .primary : .secondary,
                    valueWeight: .semibold
                )
                if let latest = desktopLatestVersionDisplay {
                    Divider()
                        .padding(.leading, 18)
                    versionRow(
                        title: String(localized: "最新可用版本"),
                        value: latest,
                        valueColor: status?.hasUpdate == true ? .indigo : .secondary,
                        valueWeight: status?.hasUpdate == true ? .bold : .medium
                    )
                }
            }
            .background(Color(uiColor: .secondarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .stroke(cardBorderColor, lineWidth: 0.5)
            )

            if let running = status?.runningCount, running > 0, status?.hasUpdate == true {
                noticeBanner(
                    icon: "exclamationmark.triangle.fill",
                    color: .orange,
                    text: String(localized: "当前有 \(running) 个活跃会话正在运行。Antigravity 2.35.1+ 重启后会自动恢复会话，但仍建议等关键操作完成后更新。", locale: AppUILanguage.westernDigitLocale),
                    textColor: .secondary
                )
            }

            if let msg = desktopMessageText {
                noticeBanner(icon: "checkmark.circle.fill", color: .green, text: msg, textColor: .green)
            }

            if let err = desktopErrorText {
                noticeBanner(icon: "exclamationmark.circle.fill", color: status == nil ? .orange : .red, text: err, textColor: status == nil ? .secondary : .red)
            }

            if status?.hasUpdate == true {
                Button {
                    showConfirmDesktopApply = true
                } label: {
                    HStack(spacing: 8) {
                        if isApplyingDesktop {
                            ProgressView().tint(.white)
                        }
                        Text(isApplyingDesktop ? String(localized: "正在通知桌面端...") : String(localized: "立即应用更新并重启桌面端"))
                            .font(.system(size: 15.5, weight: .semibold))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 5)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .tint(.indigo)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                .disabled(isApplyingDesktop)
            }
        }
    }

    private var gatewaySection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeaderRow(
                title: String(localized: "mgy 网关"),
                badgeText: isGatewayBehindClient
                    ? String(localized: "版本落后")
                    : (gatewayHasMatchedUpdate ? String(localized: "有新版") : nil)
            )

            if gatewayUnsupported {
                VStack(spacing: 0) {
                    versionRow(
                        title: String(localized: "当前手机端版本"),
                        value: versionGuard.clientVersionDisplay,
                        valueColor: .primary,
                        valueWeight: .semibold
                    )
                    Divider().padding(.leading, 18)
                    versionRow(
                        title: String(localized: "当前网关版本"),
                        value: gatewayCurrentVersionDisplay,
                        valueColor: isGatewayBehindClient ? .orange : .secondary,
                        valueWeight: .semibold
                    )
                }
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .stroke(cardBorderColor, lineWidth: 0.5)
                )

                noticeBanner(
                    icon: "info.circle.fill",
                    color: .orange,
                    text: String(localized: "当前网关版本暂不支持远程自更新检测，请在电脑端执行 mgy update 升级，或一键转发给 Agent 协助升级。"),
                    textColor: .secondary
                )
            } else {
                VStack(spacing: 0) {
                    versionRow(
                        title: String(localized: "当前手机端版本"),
                        value: versionGuard.clientVersionDisplay,
                        valueColor: .primary,
                        valueWeight: .semibold
                    )
                    Divider()
                        .padding(.leading, 18)
                    versionRow(
                        title: String(localized: "当前网关版本"),
                        value: gatewayCurrentVersionDisplay,
                        valueColor: isGatewayBehindClient ? .orange : (gatewayStatus != nil ? .primary : .secondary),
                        valueWeight: .semibold
                    )
                    Divider()
                        .padding(.leading, 18)
                    ViewThatFits(in: .horizontal) {
                        HStack(spacing: 12) {
                            Text("更新通道")
                                .font(.system(size: 15))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                            Spacer(minLength: 10)
                            Picker("更新通道", selection: $selectedGatewayChannel) {
                                Text("正式版").tag("stable")
                                Text("Beta").tag("beta")
                            }
                            .pickerStyle(.segmented)
                            .labelsHidden()
                            .fixedSize(horizontal: true, vertical: false)
                            .frame(minWidth: 152)
                        }

                        VStack(alignment: .leading, spacing: 8) {
                            Text("更新通道")
                                .font(.system(size: 15))
                                .foregroundColor(.secondary)
                                .lineLimit(1)
                            Picker("更新通道", selection: $selectedGatewayChannel) {
                                Text("正式版").tag("stable")
                                Text("Beta").tag("beta")
                            }
                            .pickerStyle(.segmented)
                            .labelsHidden()
                        }
                    }
                    .disabled(isLoading || isGatewayBusy)
                    .onChange(of: selectedGatewayChannel) { _, _ in
                        guard !isGatewayBusy else { return }
                        isLoading = true
                        loadedGatewayChannel = nil
                        gatewayMessageText = nil
                        gatewayErrorText = nil
                        Task { await runLoadAllUpdates(forceGatewayRefresh: true, forceRestart: true) }
                    }
                    .padding(.horizontal, 18)
                    .padding(.vertical, 11)
                    if let latest = gatewayLatestVersionDisplay {
                        Divider()
                            .padding(.leading, 18)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: latest,
                            valueColor: gatewayHasMatchedUpdate ? .indigo : .secondary,
                            valueWeight: gatewayHasMatchedUpdate ? .bold : .medium
                        )
                    } else if let checkErr = matchedGatewayStatus?.checkError, !checkErr.isEmpty {
                        Divider()
                            .padding(.leading, 18)
                        versionRow(
                            title: String(localized: "最新可用版本"),
                            value: String(localized: "检测失败"),
                            valueColor: .orange,
                            valueWeight: .medium
                        )
                    }
                }
                .background(Color(uiColor: .secondarySystemGroupedBackground))
                .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 16, style: .continuous)
                        .stroke(cardBorderColor, lineWidth: 0.5)
                )

                if isGatewayBehindClient && !isGatewayBusy {
                    noticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        color: .orange,
                        text: isLegacyBetaChannelUnsupported
                            ? String(localized: "当前网关版本落后于手机端，可能导致部分新功能缺失或接口异常；旧版网关暂不支持远程直切 Beta 通道，可点击下方按钮转发给 Agent 协助升级。")
                            : String(localized: "当前网关版本落后于手机端，版本不匹配可能导致部分新功能缺失或接口异常，建议升级至匹配版本。"),
                        textColor: .secondary
                    )
                }

                if isGatewayBusy {
                    HStack(spacing: 12) {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.indigo)
                        Text(gatewayStageDisplayText)
                            .font(.system(size: 13.5, weight: .medium))
                            .foregroundColor(.indigo)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 16)
                    .padding(.vertical, 13)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.10))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                }

                if let running = matchedGatewayStatus?.runningCount, running > 0, gatewayHasMatchedUpdate, !isGatewayBusy {
                    noticeBanner(
                        icon: "exclamationmark.triangle.fill",
                        color: .orange,
                        text: String(localized: "当前有 \(running) 个活跃会话正在运行。重启 mgy 网关会短暂断开重连，不会中断电脑端任务。", locale: AppUILanguage.westernDigitLocale),
                        textColor: .secondary
                    )
                }

                if let msg = gatewayMessageText {
                    noticeBanner(icon: "checkmark.circle.fill", color: .green, text: msg, textColor: .green)
                }

                if let err = gatewayErrorText {
                    noticeBanner(icon: "exclamationmark.circle.fill", color: .red, text: err, textColor: .red)
                }

                if gatewayHasMatchedUpdate && !isLoading && !isGatewayBusy {
                    if matchedGatewayStatus?.canSelfUpdate == true {
                        Button {
                            showConfirmGatewayApply = true
                        } label: {
                            HStack(spacing: 8) {
                                Text(selectedGatewayChannel == "beta"
                                     ? String(localized: "升级并重启 mgy 网关 (Beta)")
                                     : String(localized: "升级并重启 mgy 网关"))
                                    .font(.system(size: 15.5, weight: .semibold))
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 5)
                        }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.large)
                        .tint(.indigo)
                        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                    } else {
                        let reason = matchedGatewayStatus?.cannotUpdateReason?.trimmingCharacters(in: .whitespacesAndNewlines)
                        noticeBanner(
                            icon: "terminal.fill",
                            color: .orange,
                            text: (reason?.isEmpty == false ? reason! : String(localized: "当前安装环境不支持一键覆盖，请在电脑端执行 mgy update 升级。")),
                            textColor: .secondary
                        )
                    }
                }
            }

            if shouldShowAgentFallback {
                let cmd = versionGuard.recommendedUpgradeCommand(
                    gatewayStatus: gatewayStatus,
                    isBeta: selectedGatewayChannel == "beta"
                )
                VStack(spacing: 8) {
                    Button {
                        handoffGatewayUpgradeToAgent()
                    } label: {
                        HStack(spacing: 8) {
                            Image(systemName: "arrow.turn.up.right")
                                .flipsForRightToLeftLayoutDirection(true)
                                .font(.system(size: 14, weight: .semibold))
                            Text(String(localized: "转发给 Agent 协助升级/排查"))
                                .font(.system(size: 15, weight: .semibold))
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 5)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .tint(.indigo)
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))

                    Button {
                        UIPasteboard.general.string = cmd
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        copiedUpgradeCommand = true
                        DispatchQueue.main.asyncAfter(deadline: .now() + 2.0) {
                            copiedUpgradeCommand = false
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: copiedUpgradeCommand ? "checkmark" : "doc.on.doc")
                                .font(.system(size: 12.5, weight: .medium))
                            Text(copiedUpgradeCommand ? String(localized: "已复制命令：\(cmd)") : String(localized: "复制升级命令：\(cmd)"))
                                .font(.system(size: 13, weight: .medium, design: .monospaced))
                                .lineLimit(1)
                                .truncationMode(.middle)
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 3)
                    }
                    .buttonStyle(.bordered)
                    .controlSize(.regular)
                    .tint(.secondary)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
            }
        }
    }

    private func handoffGatewayUpgradeToAgent() {
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        if let pid = targetProfileId, pid != GatewayProfileStore.shared.activeProfileId {
            _ = GatewaySwitcher.shared.switchTo(profileId: pid, showToast: true)
        }
        let prompt = versionGuard.buildAgentUpgradePrompt(
            gatewayStatus: gatewayStatus,
            errorMessage: gatewayErrorText,
            unsupported: gatewayUnsupported,
            isBeta: selectedGatewayChannel == "beta"
        )
        NotificationCenter.default.post(
            name: .startGatewayUpgradeAgentSession,
            object: prompt
        )
    }

    private func sectionHeaderRow(title: String, badgeText: String?) -> some View {
        HStack(spacing: 8) {
            Text(title)
                .font(.system(size: 13.5, weight: .semibold))
                .foregroundColor(.secondary)
            if let badge = badgeText {
                Text(badge)
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundColor(.white)
                    .padding(.horizontal, 6.5)
                    .padding(.vertical, 2)
                    .background(Color.indigo)
                    .clipShape(Capsule())
            }
            Spacer()
        }
        .padding(.horizontal, 4)
    }

    private func noticeBanner(icon: String, color: Color, text: String, textColor: Color) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 15))
                .foregroundColor(color)
                .padding(.top, 1)
            Text(text)
                .font(.system(size: 13.5, weight: textColor == .green ? .medium : .regular))
                .foregroundColor(textColor)
                .lineSpacing(3)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 13)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(color.opacity(colorScheme == .dark ? 0.14 : 0.10))
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private func versionRow(
        title: String,
        value: String,
        valueColor: Color,
        valueWeight: Font.Weight
    ) -> some View {
        HStack(spacing: 12) {
            Text(title)
                .font(.system(size: 15))
                .foregroundColor(.secondary)
            Spacer(minLength: 12)
            Text(value)
                .font(.system(size: 15.5, weight: valueWeight, design: .monospaced))
                .foregroundColor(valueColor)
        }
        .padding(.horizontal, 18)
        .padding(.vertical, 15)
    }

    @MainActor
    private func runLoadAllUpdates(forceGatewayRefresh: Bool, forceRestart: Bool = false) async {
        let targetChannel = selectedGatewayChannel
        if let existing = loadTask {
            let channelChanged = (inFlightGatewayChannel != targetChannel)
            if !forceRestart && !channelChanged && (!forceGatewayRefresh || isForcedLoadInFlight) {
                await existing.value
                return
            }
            existing.cancel()
            loadTask = nil
            isForcedLoadInFlight = false
            inFlightGatewayChannel = nil
        }

        let generation = loadGeneration &+ 1
        loadGeneration = generation
        isForcedLoadInFlight = forceGatewayRefresh
        inFlightGatewayChannel = targetChannel

        // Run inside an independent Task so SwiftUI cancelling `.refreshable` or transient
        // sheet/navigation gestures cannot abort in-flight host-update requests.
        let task = Task { @MainActor in
            await performLoadAllUpdates(
                forceGatewayRefresh: forceGatewayRefresh,
                gatewayChannel: targetChannel,
                generation: generation
            )
        }
        loadTask = task
        await task.value
    }

    @MainActor
    private func performLoadAllUpdates(forceGatewayRefresh: Bool, gatewayChannel: String, generation: UInt64) async {
        defer {
            if loadGeneration == generation {
                isLoading = false
                loadTask = nil
                isForcedLoadInFlight = false
                inFlightGatewayChannel = nil
            }
        }
        isLoading = true
        desktopErrorText = nil
        gatewayErrorText = nil

        let resolved: (baseURL: URL, context: GatewayRequestContext?)
        do {
            resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: forceGatewayRefresh)
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            gatewayErrorText = error.localizedDescription
            return
        }
        guard loadGeneration == generation, !Task.isCancelled else { return }

        async let desktopTask: Void = loadDesktopUpdate(gw: resolved.baseURL, context: resolved.context, generation: generation)
        async let gatewayTask: Void = loadGatewayUpdate(gw: resolved.baseURL, context: resolved.context, refresh: forceGatewayRefresh, channel: gatewayChannel, generation: generation)
        _ = await (desktopTask, gatewayTask)

        guard loadGeneration == generation, !Task.isCancelled else { return }
        onStatusUpdated?(status, gatewayStatus)
    }

    @MainActor
    private func loadDesktopUpdate(gw: URL, context: GatewayRequestContext?, generation: UInt64) async {
        do {
            let st = try await APIClient.shared.fetchDesktopUpdateStatus(baseURL: gw, context: context)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            status = st
            desktopErrorText = nil
            let targetVer = (st.latestVersion?.isEmpty == false ? st.latestVersion : st.currentVersion)
            if let cl = try? await APIClient.shared.fetchDesktopChangelog(version: targetVer, baseURL: gw, context: context),
               loadGeneration == generation,
               !Task.isCancelled,
               let md = cl.markdown, !md.isEmpty {
                changelogMarkdown = md
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func loadGatewayUpdate(gw: URL, context: GatewayRequestContext?, refresh: Bool, channel reqChannel: String, generation: UInt64) async {
        do {
            let gSt = try await APIClient.shared.fetchGatewaySelfUpdateStatus(baseURL: gw, refresh: refresh, channel: reqChannel, context: context)
            guard loadGeneration == generation, !Task.isCancelled else { return }
            gatewayUnsupported = false
            gatewayStatus = gSt
            loadedGatewayChannel = reqChannel
            gatewayErrorText = nil
            if isTargetStillActive {
                versionGuard.observeSelfUpdateStatus(gSt, expectedProfileId: targetProfileId)
            }
            if gSt.state == "failed", let err = gSt.error, !err.isEmpty {
                gatewayErrorText = err
            }
            if gSt.isInProgress {
                startPollingGatewayUpdate(
                    gw: gw,
                    context: context,
                    previousVersion: gSt.currentVersion ?? "",
                    expectedVersion: gSt.targetVersion ?? gSt.latestVersion,
                    resumingActiveUpdate: true
                )
            }
        } catch let apiErr as APIError {
            if Task.isCancelled || loadGeneration != generation { return }
            if case .serverError(let code, _) = apiErr, code == 404 {
                gatewayUnsupported = true
                loadedGatewayChannel = nil
                if isTargetStillActive {
                    versionGuard.checkIfNeeded(force: false, allowAlert: false)
                }
            } else {
                gatewayErrorText = apiErr.localizedDescription
            }
        } catch {
            if isRequestCancellation(error) || loadGeneration != generation { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyDesktopUpdate() async {
        isApplyingDesktop = true
        desktopErrorText = nil
        defer { isApplyingDesktop = false }
        do {
            let resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: true)
            let resp = try await APIClient.shared.applyDesktopUpdate(baseURL: resolved.baseURL, context: resolved.context)
            desktopMessageText = resp.message ?? String(localized: "已通知桌面端应用更新并重启")
        } catch {
            if isRequestCancellation(error) { return }
            desktopErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func triggerApplyGatewayUpdate() async {
        isApplyingGateway = true
        gatewayErrorText = nil
        gatewayMessageText = nil
        let prevVer = gatewayStatus?.currentVersion ?? ""
        let expectedVer = matchedGatewayStatus?.latestVersion
        let reqChannel = selectedGatewayChannel
        do {
            let resolved = try await resolveVerifiedTargetEndpoint(requireIdentityCheck: true)
            let resp = try await APIClient.shared.applyGatewaySelfUpdate(
                baseURL: resolved.baseURL,
                channel: reqChannel,
                context: resolved.context
            )
            if resp.ok == false {
                isApplyingGateway = false
                gatewayErrorText = resp.error ?? String(localized: "触发 mgy 网关更新失败")
                return
            }
            startPollingGatewayUpdate(
                gw: resolved.baseURL,
                context: resolved.context,
                previousVersion: prevVer,
                expectedVersion: expectedVer
            )
        } catch {
            isApplyingGateway = false
            if isRequestCancellation(error) { return }
            gatewayErrorText = error.localizedDescription
        }
    }

    @MainActor
    private func startPollingGatewayUpdate(
        gw: URL,
        context initialContext: GatewayRequestContext?,
        previousVersion: String,
        expectedVersion: String?,
        resumingActiveUpdate: Bool = false
    ) {
        gatewayPollTask?.cancel()
        gatewayPollTask = Task { @MainActor in
            var sawRestarting = (gatewayStatus?.state == "restarting")
            var sawActiveUpdate = resumingActiveUpdate || isApplyingGateway || (gatewayStatus?.isInProgress == true)
            var sawDisconnectDuringUpdate = false
            var consecutiveIdleAfterUpdate = 0
            var consecutiveErrors = 0
            var errorStartedAt: Date? = nil
            let startedAt = Date()
            let baseTimeout: TimeInterval = 300 // 5 min base budget
            let maxTimeout: TimeInterval = 360  // extend up to 6 min while live progress keeps advancing
            let reconnectGrace: TimeInterval = 90 // 90s wall-clock reconnect grace during gateway restart
            var deadline = startedAt.addingTimeInterval(baseTimeout)
            var lastStageMsg = gatewayStatus?.stageMessage ?? ""
            var lastState = gatewayStatus?.state ?? ""

            while !Task.isCancelled && Date() < deadline {
                try? await Task.sleep(nanoseconds: 1_200_000_000)
                if Task.isCancelled { return }

                // Always stay pinned to targetProfileId's own endpoints & credentials so a gateway restart
                // or sibling profile switch can never cause polling or status updates to drift across hosts.
                let pollContext = isMultiGateway ? (resolveTargetContext() ?? initialContext) : nil
                let pollBaseURL = candidateTargetURLs(context: pollContext ?? resolveTargetContext()).first ?? gw
                let pollChannel = selectedGatewayChannel
                do {
                    let st = try await APIClient.shared.fetchGatewaySelfUpdateStatus(
                        baseURL: pollBaseURL,
                        refresh: false,
                        channel: pollChannel,
                        context: pollContext
                    )
                    consecutiveErrors = 0
                    errorStartedAt = nil
                    gatewayStatus = st
                    loadedGatewayChannel = pollChannel

                    let curStageMsg = st.stageMessage ?? ""
                    let curState = st.state ?? ""
                    if st.isInProgress && (curStageMsg != lastStageMsg || curState != lastState) {
                        lastStageMsg = curStageMsg
                        lastState = curState
                        let extended = min(startedAt.addingTimeInterval(maxTimeout), Date().addingTimeInterval(90))
                        if extended > deadline {
                            deadline = extended
                        }
                    }

                    if st.state == "restarting" {
                        sawRestarting = true
                        sawActiveUpdate = true
                        consecutiveIdleAfterUpdate = 0
                        isWaitingGatewayReconnect = true
                        continue
                    }

                    if st.isInProgress {
                        sawActiveUpdate = true
                        consecutiveIdleAfterUpdate = 0
                        continue
                    }

                    if st.state == "failed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = st.error ?? String(localized: "mgy 网关更新失败")
                        onStatusUpdated?(status, st)
                        return
                    }

                    let cur = st.currentVersion ?? ""
                    let versionChanged = !cur.isEmpty && !previousVersion.isEmpty && cur != previousVersion
                    let reachedExpected = !(expectedVersion ?? "").isEmpty && cur == expectedVersion
                    if sawRestarting || versionChanged || reachedExpected || st.state == "completed" {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        if !cur.isEmpty && (versionChanged || reachedExpected || sawRestarting) {
                            gatewayMessageText = String(localized: "mgy 网关已升级至 v\(cur)")
                        } else {
                            gatewayMessageText = st.stageMessage ?? String(localized: "mgy 网关更新完成")
                        }
                        let refreshContext = isMultiGateway ? (resolveTargetContext() ?? pollContext) : nil
                        let refreshBaseURL = candidateTargetURLs(context: refreshContext ?? resolveTargetContext()).first ?? pollBaseURL
                        if let refreshed = try? await APIClient.shared.fetchGatewaySelfUpdateStatus(
                            baseURL: refreshBaseURL,
                            refresh: true,
                            channel: pollChannel,
                            context: refreshContext
                        ) {
                            gatewayStatus = refreshed
                            loadedGatewayChannel = pollChannel
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(refreshed, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, refreshed)
                        } else {
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(st, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, st)
                        }
                        if isTargetStillActive && (sawRestarting || versionChanged || reachedExpected) {
                            NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                        }
                        return
                    }

                    let isIdleState = (st.state == "idle" || (st.state ?? "").isEmpty)
                    if isIdleState && (sawDisconnectDuringUpdate || (sawActiveUpdate && Date().timeIntervalSince(startedAt) >= 4.0)) {
                        consecutiveIdleAfterUpdate += 1
                        if consecutiveIdleAfterUpdate >= 2 {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            let refreshContext = isMultiGateway ? (resolveTargetContext() ?? pollContext) : nil
                            let refreshBaseURL = candidateTargetURLs(context: refreshContext ?? resolveTargetContext()).first ?? pollBaseURL
                            let finalStatus = (try? await APIClient.shared.fetchGatewaySelfUpdateStatus(
                                baseURL: refreshBaseURL,
                                refresh: true,
                                channel: pollChannel,
                                context: refreshContext
                            )) ?? st
                            gatewayStatus = finalStatus
                            loadedGatewayChannel = pollChannel
                            if isTargetStillActive {
                                versionGuard.observeSelfUpdateStatus(finalStatus, expectedProfileId: targetProfileId)
                            }
                            onStatusUpdated?(status, finalStatus)
                            let finalCur = finalStatus.currentVersion ?? ""
                            let finalChanged = !finalCur.isEmpty && !previousVersion.isEmpty && finalCur != previousVersion
                            let finalReached = !(expectedVersion ?? "").isEmpty && finalCur == expectedVersion
                            if finalChanged || finalReached {
                                gatewayMessageText = String(localized: "mgy 网关已升级至 v\(finalCur)")
                                if isTargetStillActive {
                                    NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                                }
                            } else if finalStatus.updateAvailable == false {
                                gatewayMessageText = finalStatus.stageMessage ?? String(localized: "mgy 网关更新完成")
                                if isTargetStillActive && sawDisconnectDuringUpdate {
                                    NotificationCenter.default.post(name: .gatewaySelfUpdateReconnected, object: nil)
                                }
                            } else {
                                gatewayErrorText = finalStatus.error ?? String(localized: "mgy 网关更新失败")
                            }
                            return
                        }
                    }
                } catch {
                    if isRequestCancellation(error) { return }
                    consecutiveErrors += 1
                    let now = Date()
                    if errorStartedAt == nil { errorStartedAt = now }
                    if consecutiveErrors % 3 == 0 && isTargetStillActive {
                        _ = await ConnectionManager.shared.probeEndpoints()
                    }
                    // After entering restarting (or observing an active self-update before restart),
                    // brief network disconnects are expected while the host replaces & relaunches mgy.
                    if sawRestarting || isApplyingGateway || sawActiveUpdate {
                        sawDisconnectDuringUpdate = true
                        isWaitingGatewayReconnect = true
                        if now.timeIntervalSince(errorStartedAt ?? now) >= reconnectGrace && consecutiveErrors >= 15 {
                            isApplyingGateway = false
                            isWaitingGatewayReconnect = false
                            gatewayErrorText = String(localized: "网关重启重连超时，请下拉刷新检查状态")
                            return
                        }
                    } else if consecutiveErrors >= 5 {
                        isApplyingGateway = false
                        isWaitingGatewayReconnect = false
                        gatewayErrorText = error.localizedDescription
                        return
                    }
                }
            }

            isApplyingGateway = false
            isWaitingGatewayReconnect = false
            gatewayErrorText = String(localized: "等待更新超时，请下拉刷新检查当前版本")
        }
    }
}

// MARK: - 4. WorkspaceSearchTabView (Embedded inside CascadeChangesSheet)

public struct WorkspaceSearchTabView: View {
    public enum Mode: String, CaseIterable {
        case code = "代码"
        case files = "文件"
    }

    public let cascadeId: String
    public let mode: Mode

    @State private var query: String = ""
    @State private var isRegex: Bool = false
    @State private var caseSensitive: Bool = false
    @State private var isSearching: Bool = false
    @State private var codeHits: [CodeSearchHit] = []
    @State private var fileHits: [FileSearchHit] = []
    @State private var errorMessage: String? = nil
    @State private var previewData: PreviewFilePayload? = nil

    private struct PreviewFilePayload: Identifiable {
        let id: UUID
        let title: String
        let uri: String
        let highlightLine: Int?
        var content: String
        var isLoading: Bool
        var error: String?

        var isMarkdownFile: Bool {
            let candidates = [title, uri]
            for raw in candidates {
                let clean = raw
                    .trimmingCharacters(in: .whitespacesAndNewlines)
                    .split(separator: "#", maxSplits: 1).first
                    .flatMap { $0.split(separator: "?", maxSplits: 1).first }
                    .map(String.init) ?? raw
                let ext = (clean as NSString).pathExtension.lowercased()
                if ext == "md" || ext == "markdown" || ext == "rmd" || ext == "rmarkdown" {
                    return true
                }
            }
            return false
        }
    }

    public init(cascadeId: String, mode: Mode) {
        self.cascadeId = cascadeId
        self.mode = mode
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 8) {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .foregroundColor(.secondary)
                    TextField(mode == .code ? String(localized: "搜索项目代码关键词...") : String(localized: "按路径或文件名搜索..."), text: $query)
                        .font(.system(size: 14))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .submitLabel(.search)
                        .onSubmit { runSearch() }
                    if !query.isEmpty {
                        Button {
                            query = ""
                            codeHits = []
                            fileHits = []
                        } label: {
                            Image(systemName: "xmark.circle.fill").foregroundColor(.secondary)
                        }
                    }
                    Button("搜索") { runSearch() }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.small)
                        .tint(.indigo)
                        .disabled(isSearching || (mode == .code && query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty))
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .background(Color(uiColor: .secondarySystemBackground))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))

                if mode == .code {
                    HStack(spacing: 12) {
                        Toggle("正则", isOn: $isRegex)
                            .toggleStyle(.button)
                            .controlSize(.mini)
                        Toggle("区分大小写", isOn: $caseSensitive)
                            .toggleStyle(.button)
                            .controlSize(.mini)
                        Spacer()
                        if !codeHits.isEmpty {
                            Text("\(codeHits.count) 条命中")
                                .font(.system(size: 11.5))
                                .foregroundColor(.secondary)
                        }
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)

            Divider()

            if isSearching {
                VStack(spacing: 10) {
                    ProgressView()
                    Text("正在检索工作区...")
                        .font(.system(size: 13))
                        .foregroundColor(.secondary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let err = errorMessage {
                VStack(spacing: 8) {
                    Image(systemName: "exclamationmark.triangle.fill").foregroundColor(.orange)
                    Text(err).font(.system(size: 13)).foregroundColor(.secondary).multilineTextAlignment(.center)
                }
                .padding(24)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if mode == .code {
                if codeHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "输入关键词检索工作区代码") : String(localized: "未找到匹配代码"))
                } else {
                    List(codeHits) { hit in
                        Button {
                            openFilePreview(title: hit.relativePath, uri: hit.uri, line: hit.lineNumber)
                        } label: {
                            VStack(alignment: .leading, spacing: 4) {
                                HStack {
                                    Text(hit.relativePath)
                                        .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                                        .foregroundColor(.indigo)
                                        .lineLimit(1)
                                        .truncationMode(.middle)
                                    Spacer()
                                    Text("L\(hit.lineNumber)")
                                        .font(.system(size: 11, weight: .bold, design: .monospaced))
                                        .foregroundColor(.secondary)
                                }
                                Text(hit.snippet.trimmingCharacters(in: .whitespaces))
                                    .font(.system(size: 12, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(2)
                            }
                            .padding(.vertical, 2)
                        }
                        .buttonStyle(.plain)
                    }
                    .listStyle(.plain)
                }
            } else {
                if fileHits.isEmpty {
                    emptyHint(query.isEmpty ? String(localized: "点击搜索浏览或按文件名定位") : String(localized: "未找到匹配文件"))
                } else {
                    List(fileHits) { hit in
                        Button {
                            if hit.isDirectory != true {
                                openFilePreview(title: hit.relativePath, uri: hit.uri, line: nil)
                            }
                        } label: {
                            HStack(spacing: 8) {
                                Image(systemName: hit.isDirectory == true ? "folder.fill" : "doc.text")
                                    .foregroundColor(hit.isDirectory == true ? .blue : .indigo)
                                Text(hit.relativePath)
                                    .font(.system(size: 13, design: .monospaced))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                            }
                        }
                        .buttonStyle(.plain)
                    }
                    .listStyle(.plain)
                }
            }
        }
        .sheet(item: $previewData) { item in
            WorkspaceFilePreviewSheet(
                title: (item.title as NSString).lastPathComponent,
                content: item.content,
                highlightLine: item.highlightLine,
                isMarkdownFile: item.isMarkdownFile,
                isLoading: item.isLoading,
                error: item.error,
                onClose: { previewData = nil }
            )
        }
    }

    private func emptyHint(_ text: String) -> some View {
        VStack(spacing: 8) {
            Image(systemName: mode == .code ? "doc.text.magnifyingglass" : "folder.badge.questionmark")
                .font(.system(size: 28))
                .foregroundColor(.secondary)
            Text(text).font(.system(size: 13.5)).foregroundColor(.secondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func runSearch() {
        guard let gw = gatewayURL, !cascadeId.isEmpty else { return }
        isSearching = true
        errorMessage = nil
        Task { @MainActor in
            defer { isSearching = false }
            do {
                if mode == .code {
                    codeHits = try await APIClient.shared.searchWorkspaceCode(
                        cascadeId: cascadeId,
                        query: query,
                        isRegex: isRegex,
                        caseSensitive: caseSensitive,
                        baseURL: gw
                    )
                } else {
                    fileHits = try await APIClient.shared.searchWorkspaceFiles(
                        cascadeId: cascadeId,
                        query: query,
                        baseURL: gw
                    )
                }
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    private func openFilePreview(title: String, uri: String, line: Int?) {
        guard let gw = gatewayURL else { return }
        let payloadId = UUID()
        let payload = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: "", isLoading: true, error: nil)
        previewData = payload
        Task { @MainActor in
            do {
                let resp = try await APIClient.shared.fetchFileContent(uri: uri, cascadeId: cascadeId, baseURL: gw)
                if previewData?.id == payloadId {
                    previewData = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: resp.content, isLoading: false, error: nil)
                }
            } catch {
                if previewData?.id == payloadId {
                    previewData = PreviewFilePayload(id: payloadId, title: title, uri: uri, highlightLine: line, content: "", isLoading: false, error: error.localizedDescription)
                }
            }
        }
    }
}

private struct WorkspaceFilePreviewSheet: View {
    let title: String
    let content: String
    let highlightLine: Int?
    let isMarkdownFile: Bool
    let isLoading: Bool
    let error: String?
    let onClose: () -> Void

    @State private var showRawSource: Bool

    init(
        title: String,
        content: String,
        highlightLine: Int?,
        isMarkdownFile: Bool,
        isLoading: Bool,
        error: String?,
        onClose: @escaping () -> Void
    ) {
        self.title = title
        self.content = content
        self.highlightLine = highlightLine
        self.isMarkdownFile = isMarkdownFile
        self.isLoading = isLoading
        self.error = error
        self.onClose = onClose
        // Default to rendered Markdown + KaTeX preview when browsing files; keep numbered source
        // default when jumping from code search so the matched line highlight remains visible.
        self._showRawSource = State(initialValue: !isMarkdownFile || highlightLine != nil)
    }

    var body: some View {
        NavigationStack {
            Group {
                if isLoading {
                    ProgressView("正在读取文件...")
                } else if let err = error {
                    Text(err).font(.system(size: 13)).foregroundColor(.secondary).padding()
                } else if isMarkdownFile && !showRawSource {
                    ScrollView(.vertical, showsIndicators: true) {
                        MarkdownContentView(content: content)
                            .textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 16)
                            .padding(.vertical, 14)
                    }
                } else {
                    ScrollView([.vertical, .horizontal]) {
                        VStack(alignment: .leading, spacing: 2) {
                            let normalized = content.contains("\r")
                                ? content.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
                                : content
                            let lines = normalized.components(separatedBy: "\n")
                            ForEach(Array(lines.enumerated()), id: \.offset) { idx, line in
                                let lineNo = idx + 1
                                let isTarget = highlightLine == lineNo
                                HStack(alignment: .top, spacing: 10) {
                                    Text("\(lineNo)")
                                        .font(.system(size: 11, design: .monospaced))
                                        .foregroundColor(isTarget ? .orange : .secondary)
                                        .frame(width: 36, alignment: .trailing)
                                    Text(line.isEmpty ? " " : line)
                                        .font(.system(size: 12, design: .monospaced))
                                        .foregroundColor(.primary)
                                        .textSelection(.enabled)
                                }
                                .padding(.horizontal, 8)
                                .padding(.vertical, 1)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(isTarget ? Color.orange.opacity(0.16) : Color.clear)
                            }
                        }
                        .padding(.vertical, 10)
                    }
                }
            }
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                if isMarkdownFile && !isLoading && error == nil {
                    ToolbarItem(placement: .topBarLeading) {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showRawSource.toggle()
                        } label: {
                            Image(systemName: showRawSource ? "doc.richtext" : "chevron.left.forwardslash.chevron.right")
                                .font(.system(size: 15, weight: .semibold))
                        }
                        .accessibilityLabel(showRawSource ? String(localized: "文档详情") : String(localized: "查看源码"))
                    }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭", action: onClose)
                }
            }
        }
    }
}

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

    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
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

            if let err = feedbackError {
                Text(err)
                    .font(.system(size: 12))
                    .foregroundColor(.orange)
            }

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
            await loadRemotes()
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
