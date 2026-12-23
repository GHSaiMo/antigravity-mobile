import SwiftUI
import UIKit

func isRequestCancellation(_ error: Error) -> Bool {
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
    @State private var emptyReasonMessage: String? = nil
    @State private var statusBanner: String? = nil
    @State private var pollTask: Task<Void, Never>? = nil
    @State private var lastRenewAt: Date = .distantPast
    @State private var didInitialNavigate: Bool = false

    public init(cascadeId: String? = nil, initialNavigateURL: String? = nil) {
        self.cascadeId = cascadeId
        self.initialNavigateURL = initialNavigateURL
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }

    public static func sanitizedCascadeId(_ cascadeId: String?) -> String? {
        guard let raw = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        let lower = raw.lowercased()
        if lower.hasPrefix("local_draft_") || lower.hasPrefix("draft_") {
            return nil
        }
        if lower == "global" || lower == "home" || lower == "newconversation" || lower == "customview" {
            return nil
        }
        if raw.contains(":") || raw.rangeOfCharacter(from: .whitespacesAndNewlines) != nil {
            return nil
        }
        return raw
    }

    private var effectiveCascadeId: String? {
        Self.sanitizedCascadeId(cascadeId)
    }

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
                        .environment(\.layoutDirection, .leftToRight)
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
                            Text("正在连接内置浏览器画面...")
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
                        VStack(spacing: 10) {
                            Image(systemName: "safari")
                                .font(.system(size: 30))
                                .foregroundColor(.secondary)
                            Text(emptyReasonMessage ?? String(localized: "暂无可用浏览器标签页"))
                                .font(.system(size: 13))
                                .foregroundColor(.secondary)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 24)
                            if effectiveCascadeId != nil {
                                Button("重试连接") {
                                    Task { await bootstrapViewer() }
                                }
                                .buttonStyle(.bordered)
                            }
                        }
                    }

                    if let banner = statusBanner {
                        VStack {
                            Spacer()
                            Text(banner)
                                .font(.system(size: 12, weight: .medium))
                                .foregroundColor(.white)
                                .multilineTextAlignment(.center)
                                .padding(.horizontal, 12)
                                .padding(.vertical, 6)
                                .background(Color.black.opacity(0.72))
                                .clipShape(Capsule())
                                .padding(.horizontal, 16)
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
                        ScrollView(.horizontal, showsIndicators: false) {
                            HStack(spacing: 8) {
                                Button { sendWheel(deltaY: -360) } label: {
                                    Label("上滑", systemImage: "arrow.up")
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)

                                Button { sendWheel(deltaY: 360) } label: {
                                    Label("下滑", systemImage: "arrow.down")
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)

                                Button { sendKey(key: "Enter", code: "Enter", keyCode: 13) } label: {
                                    Text("回车")
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)

                                Button { sendKey(key: "Backspace", code: "Backspace", keyCode: 8) } label: {
                                    Image(systemName: "delete.backward")
                                        .font(.system(size: 11.5))
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)

                                if let img = frameImage {
                                    Button {
                                        UIImageWriteToSavedPhotosAlbum(img, nil, nil, nil)
                                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                        statusBanner = String(localized: "已保存浏览器图片到相册")
                                    } label: {
                                        Label("保存图片", systemImage: "square.and.arrow.down")
                                            .font(.system(size: 11.5, weight: .medium))
                                            .lineLimit(1)
                                            .fixedSize(horizontal: true, vertical: false)
                                    }
                                    .buttonStyle(.bordered)
                                    .controlSize(.mini)
                                }

                                Button { Task { await fetchFrameOnce() } } label: {
                                    Label("刷新", systemImage: "camera.viewfinder")
                                        .font(.system(size: 11.5, weight: .medium))
                                        .lineLimit(1)
                                        .fixedSize(horizontal: true, vertical: false)
                                }
                                .buttonStyle(.bordered)
                                .controlSize(.mini)
                            }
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
            let cid = effectiveCascadeId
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
        emptyReasonMessage = nil
        guard let cid = effectiveCascadeId else {
            emptyReasonMessage = String(localized: "请先进入一个具体对话，再接管该对话的内置浏览器标签页")
            isLoading = false
            return
        }
        do {
            let tabsResp = try await APIClient.shared.fetchBrowserTabs(cascadeId: cid, baseURL: gw)
            if tabsResp.needsConversation == true {
                emptyReasonMessage = String(localized: "请先进入一个具体对话，再接管该对话的内置浏览器标签页")
                isLoading = false
                return
            }
            let list = tabsResp.tabs ?? []
            tabs = list
            if list.isEmpty {
                if tabsResp.hasBrowserHost == true {
                    emptyReasonMessage = String(localized: "当前对话暂无可接管的内置浏览器标签页，请先让 Agent 在 Antigravity 内置浏览器中打开网页（不支持系统 Chrome/Safari）")
                } else {
                    emptyReasonMessage = String(localized: "桌面端尚未启用内置浏览器远程流（需保持 Antigravity 窗口开启，且账号已开通远程浏览器流功能）")
                }
                isLoading = false
                return
            }
            let chosen = list.first(where: { $0.active == true }) ?? list.first
            selectedTabId = chosen?.tabId
            if let u = chosen?.url { addressText = u }
            if let w = chosen?.widthPx, w > 0 { frameWidthPx = w }
            if let h = chosen?.heightPx, h > 0 { frameHeightPx = h }

            let openResp = try await APIClient.shared.openBrowserView(cascadeId: cid, tabId: selectedTabId, baseURL: gw)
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
        guard tabId != selectedTabId || sessionId == nil else { return }
        guard let gw = gatewayURL, let cid = effectiveCascadeId else { return }
        pollTask?.cancel()
        pollTask = nil
        if let prevSid = sessionId {
            if let prevTok = controlToken, !prevTok.isEmpty {
                try? await APIClient.shared.releaseBrowserControl(
                    cascadeId: cid,
                    sessionId: prevSid,
                    tabId: selectedTabId,
                    controlToken: prevTok,
                    baseURL: gw
                )
            }
            try? await APIClient.shared.closeBrowserView(sessionId: prevSid, baseURL: gw)
        }
        controlToken = nil
        isControlling = false
        sessionId = nil
        selectedTabId = tabId
        frameImage = nil
        isLoading = true
        errorMessage = nil
        do {
            let openResp = try await APIClient.shared.openBrowserView(cascadeId: cid, tabId: tabId, baseURL: gw)
            sessionId = openResp.sessionId
            if let tid = openResp.tab?.tabId, !tid.isEmpty { selectedTabId = tid }
            if let u = openResp.tab?.url, !u.isEmpty { addressText = u }
            lastRenewAt = Date()
            await fetchFrameOnce()
            isLoading = false
            startPolling()
        } catch {
            if !isRequestCancellation(error) {
                errorMessage = error.localizedDescription
            }
            isLoading = false
        }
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
                cascadeId: effectiveCascadeId,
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
                cascadeId: effectiveCascadeId,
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
            cascadeId: effectiveCascadeId,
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
                    cascadeId: effectiveCascadeId,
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
                    cascadeId: effectiveCascadeId,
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
            ["kind": .string("pointer_down"), "x": .int(x), "y": .int(y), "button": .string("MOUSE_BUTTON_LEFT"), "buttons": .int(1), "clickCount": .int(1)],
            ["kind": .string("pointer_up"), "x": .int(x), "y": .int(y), "button": .string("MOUSE_BUTTON_LEFT"), "buttons": .int(0), "clickCount": .int(1)]
        ]
        Task { @MainActor in
            do {
                _ = try await APIClient.shared.controlBrowserTab(
                    cascadeId: effectiveCascadeId,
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
                cascadeId: effectiveCascadeId,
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
                cascadeId: effectiveCascadeId,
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
                cascadeId: effectiveCascadeId,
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
    public let cascadeId: String?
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
        cascadeId: String? = nil,
        onCompleted: @escaping () -> Void
    ) {
        self.title = title
        self.authUrl = authUrl
        self.isLoopbackCallback = isLoopbackCallback
        self.mcpServerName = mcpServerName
        self.cascadeId = cascadeId
        self.onCompleted = onCompleted
    }

    private var gatewayURL: URL? { AppSettings.shared.gatewayURL ?? AppSettings.shared.serverURL }
    private var canTakeoverInBrowser: Bool {
        isLoopbackCallback && BrowserViewerSheet.sanitizedCascadeId(cascadeId) != nil
    }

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
                        .environment(\.layoutDirection, .leftToRight)
                }

                Section(
                    header: Text("推荐授权方式"),
                    footer: Text(isLoopbackCallback
                        ? (canTakeoverInBrowser
                            ? String(localized: "此授权回调指向电脑端 127.0.0.1，推荐直接在电脑内置浏览器中接管登录；也可先在手机浏览器完成登录，再将最后跳转失败的 http://127.0.0.1 链接粘贴到下方转发回电脑端。")
                            : String(localized: "此授权回调指向电脑端 127.0.0.1，请先在手机浏览器完成登录，再将最后跳转失败的 http://127.0.0.1 链接粘贴到下方转发回电脑端。"))
                        : String(localized: "点击下方按钮在系统浏览器完成授权后返回刷新状态即可。"))
                ) {
                    if canTakeoverInBrowser {
                        Button {
                            showBrowserViewer = true
                        } label: {
                            Label("在内置浏览器中接管登录（推荐）", systemImage: "safari.fill")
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
                        Label("在手机浏览器中打开授权页", systemImage: "arrow.up.forward.square")
                            .font(.system(size: isLoopbackCallback && !canTakeoverInBrowser ? 14.5 : 14, weight: isLoopbackCallback && !canTakeoverInBrowser ? .semibold : .regular))
                            .foregroundColor(isLoopbackCallback && !canTakeoverInBrowser ? .indigo : .primary)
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
                            .environment(\.layoutDirection, .leftToRight)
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
                            .environment(\.layoutDirection, .leftToRight)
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
            BrowserViewerSheet(cascadeId: cascadeId, initialNavigateURL: authUrl)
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

