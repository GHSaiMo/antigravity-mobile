import Foundation
import Combine

// MARK: - Wire Envelopes & Error Type

nonisolated private struct PushChannelsListResponse: Decodable, Sendable {
    let channels: [ExternalPushChannel]
    enum CodingKeys: String, CodingKey { case channels }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        channels = try c.decodeIfPresent([ExternalPushChannel].self, forKey: .channels) ?? []
    }
}

nonisolated private struct PushChannelSingleResponse: Decodable, Sendable {
    let channel: ExternalPushChannel
}

nonisolated private struct PushChannelErrorResponse: Decodable, Sendable {
    let error: String?
    let message: String?
}

public nonisolated enum ExternalPushChannelActionError: Error, LocalizedError, Sendable {
    case message(String)
    public var errorDescription: String? {
        switch self { case .message(let text): return text }
    }
}

// MARK: - External Push Channels Store & 6-Endpoint Client

/// 管理网关外部推送渠道列表状态并封装 `/api/v1/push/channels*` 全部 6 个 REST 接口。
/// 统一复用 `NetworkTransport.shared.send(request:)`（自动注入 Bearer、`Accept-Language`、
/// E2EE 中继加密与 Tailscale / LAN 路由容灾）。
@MainActor
public final class ExternalPushChannelsStore: ObservableObject {
    public static let shared = ExternalPushChannelsStore()

    @Published public private(set) var channels: [ExternalPushChannel] = []
    @Published public private(set) var isSupported: Bool = true
    @Published public private(set) var isLoading: Bool = false
    @Published public private(set) var hasLoadedOnce: Bool = false
    @Published public private(set) var lastError: String? = nil

    private var lastLoadedScopeKey: String? = nil
    private var demoChannels: [ExternalPushChannel]? = nil
    private var inFlightFetch: Task<Void, Never>? = nil
    private var inFlightFetchEpoch: UInt64? = nil
    private var inFlightFetchID: UInt64 = 0
    private var nextFetchID: UInt64 = 1

    private static let defaultTimeout: TimeInterval = 12.0
    /// 略大于网关侧 15 秒推送测试超时，并触发 `NetworkTransport` 扩展超时会话（> 15s 且 != 60s）。
    private static let testTimeout: TimeInterval = 18.0

    private init() {}

    public var enabledCount: Int { channels.filter(\.enabled).count }
    public var totalCount: Int { channels.count }

    /// L2「提醒内容」入口行右侧紧凑摘要。
    public var entrySummary: String {
        if !isSupported { return String(localized: "需升级网关") }
        if !hasLoadedOnce && channels.isEmpty { return "" }
        if channels.isEmpty { return String(localized: "未配置") }
        return String(localized: "已启用 \(enabledCount)/\(totalCount)", locale: AppUILanguage.westernDigitLocale)
    }

    /// L3 渠道列表区块头部胶囊摘要。
    public var headerBadgeText: String {
        channels.isEmpty ? "" : String(localized: "已启用 \(enabledCount) / \(totalCount)", locale: AppUILanguage.westernDigitLocale)
    }

    public func clearError() { lastError = nil }

    /// 切换已配对网关时立即清空旧网关渠道缓存并取消在途请求，防止跨网关残留数据或状态串扰。
    public func resetForGatewaySwitch() {
        inFlightFetch?.cancel()
        inFlightFetch = nil
        inFlightFetchEpoch = nil
        inFlightFetchID = 0
        channels = []
        isSupported = true
        isLoading = false
        hasLoadedOnce = false
        lastError = nil
        lastLoadedScopeKey = nil
    }

    private func resolvedDemoChannels() -> [ExternalPushChannel] {
        if let existing = demoChannels { return existing }
        let seeded = ExternalPushChannel.demoFixtures()
        demoChannels = seeded
        return seeded
    }

    /// 首次进入或切换网关 / 演示模式时自动拉取最新渠道列表。
    public func refreshIfNeeded() async {
        if !hasLoadedOnce || lastLoadedScopeKey != currentScopeKey() {
            await fetchChannels()
        }
    }

    // MARK: - 1. GET /api/v1/push/channels

    public func fetchChannels() async {
        let currentEpoch = GatewayRuntimeState.shared.epoch
        if let existing = inFlightFetch, inFlightFetchEpoch == currentEpoch {
            await existing.value
            return
        }
        inFlightFetch?.cancel()
        let fetchID = nextFetchID
        nextFetchID &+= 1
        let task = Task { @MainActor in await performFetchChannels(expectedEpoch: currentEpoch) }
        inFlightFetch = task
        inFlightFetchEpoch = currentEpoch
        inFlightFetchID = fetchID
        await task.value
        if inFlightFetchID == fetchID {
            inFlightFetch = nil
            inFlightFetchEpoch = nil
        }
    }

    private func performFetchChannels(expectedEpoch reqEpoch: UInt64) async {
        let scope = currentScopeKey()
        if AppSettings.shared.isDemoMode {
            isSupported = true; channels = resolvedDemoChannels(); lastError = nil
            hasLoadedOnce = true; lastLoadedScopeKey = scope
            return
        }
        if lastLoadedScopeKey != scope {
            channels = []
            isSupported = true
            hasLoadedOnce = false
            lastError = nil
        }
        guard let request = makeRequest(id: nil, trailingSegment: nil, method: "GET", timeout: Self.defaultTimeout) else {
            channels = []; isSupported = true; lastError = nil
            hasLoadedOnce = true; lastLoadedScopeKey = scope
            return
        }

        isLoading = true
        defer {
            if GatewayRuntimeState.shared.epoch == reqEpoch {
                isLoading = false
            }
        }

        do {
            let (data, response) = try await NetworkTransport.shared.send(request: request)
            guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else { return }
            guard let http = response as? HTTPURLResponse else {
                lastError = String(localized: "推送渠道同步失败"); return
            }
            if http.statusCode == 404 {
                isSupported = false; channels = []; lastError = nil
                hasLoadedOnce = true; lastLoadedScopeKey = scope
                return
            }
            if http.statusCode == 401 {
                APIClient.shared.postTokenRevokedIfCurrentEpoch(reqEpoch, url: request.url, data: data)
            }
            guard (200...299).contains(http.statusCode) else {
                lastError = extractErrorMessage(from: data, statusCode: http.statusCode, fallback: String(localized: "推送渠道同步失败"))
                return
            }
            let decoded = try JSONDecoder().decode(PushChannelsListResponse.self, from: data)
            isSupported = true; channels = decoded.channels; lastError = nil
            hasLoadedOnce = true; lastLoadedScopeKey = scope
        } catch is CancellationError {
            return
        } catch {
            if GatewayRuntimeState.shared.epoch == reqEpoch { lastError = String(localized: "推送渠道同步失败") }
        }
    }

    // MARK: - 2. PUT /api/v1/push/channels/{id} (Toggle Only)

    @discardableResult
    public func toggleChannel(_ channel: ExternalPushChannel, enabled: Bool) async -> Bool {
        guard let idx = channels.firstIndex(where: { $0.id == channel.id }) else { return false }
        let startEpoch = GatewayRuntimeState.shared.epoch
        let previous = channels[idx]
        let optimistic = previous.withEnabled(enabled)
        channels[idx] = optimistic
        lastError = nil

        if AppSettings.shared.isDemoMode {
            var currentDemo = resolvedDemoChannels()
            if let demoIdx = currentDemo.firstIndex(where: { $0.id == channel.id }) { currentDemo[demoIdx] = optimistic }
            demoChannels = currentDemo
            return true
        }
        let body = try? JSONSerialization.data(withJSONObject: ExternalPushValidator.buildTogglePayload(enabled: enabled))
        switch await sendMutatingRequest(id: channel.id, trailingSegment: nil, method: "PUT", timeout: Self.defaultTimeout, jsonBody: body, fallbackError: String(localized: "推送渠道同步失败")) {
        case .success(let (data, reqEpoch)):
            guard GatewayRuntimeState.shared.epoch == reqEpoch else { return false }
            if let decoded = try? JSONDecoder().decode(PushChannelSingleResponse.self, from: data) { replaceChannel(decoded.channel) }
            lastError = nil
            return true
        case .failure(let err):
            guard GatewayRuntimeState.shared.epoch == startEpoch else { return false }
            rollbackChannel(previous)
            lastError = err.localizedDescription
            return false
        }
    }

    // MARK: - 3. POST /api/v1/push/channels

    public func createChannel(draft: ExternalPushChannelDraft) async -> Result<ExternalPushChannel, ExternalPushChannelActionError> {
        if AppSettings.shared.isDemoMode {
            var currentDemo = resolvedDemoChannels()
            let created = buildDemoChannel(id: "demo-\(UUID().uuidString.prefix(8).lowercased())", draft: draft, existing: nil)
            currentDemo.append(created); demoChannels = currentDemo; channels = currentDemo; lastError = nil
            return .success(created)
        }
        let body = try? JSONSerialization.data(withJSONObject: draft.buildRequestDictionary(includeID: false))
        let res = await sendMutatingRequest(id: nil, trailingSegment: nil, method: "POST", timeout: Self.defaultTimeout, jsonBody: body, fallbackError: String(localized: "保存失败"))
        return decodeChannelResult(res, appendOnly: true)
    }

    // MARK: - 4. PUT /api/v1/push/channels/{id}

    public func updateChannel(id: String, draft: ExternalPushChannelDraft) async -> Result<ExternalPushChannel, ExternalPushChannelActionError> {
        if AppSettings.shared.isDemoMode {
            var currentDemo = resolvedDemoChannels()
            let existing = currentDemo.first(where: { $0.id == id })
            if existing?.isEnvReadOnly == true {
                return .failure(.message(String(localized: "环境变量渠道不可在界面删除，可点击测试验证连通性")))
            }
            let updated = buildDemoChannel(id: id, draft: draft, existing: existing)
            if let idx = currentDemo.firstIndex(where: { $0.id == id }) { currentDemo[idx] = updated } else { currentDemo.append(updated) }
            demoChannels = currentDemo; channels = currentDemo; lastError = nil
            return .success(updated)
        }
        let body = try? JSONSerialization.data(withJSONObject: draft.buildRequestDictionary(includeID: false))
        let res = await sendMutatingRequest(id: id, trailingSegment: nil, method: "PUT", timeout: Self.defaultTimeout, jsonBody: body, fallbackError: String(localized: "保存失败"))
        return decodeChannelResult(res, appendOnly: false)
    }

    // MARK: - 5. DELETE /api/v1/push/channels/{id}

    public func deleteChannel(id: String) async -> Result<Void, ExternalPushChannelActionError> {
        if AppSettings.shared.isDemoMode {
            var currentDemo = resolvedDemoChannels()
            if currentDemo.first(where: { $0.id == id })?.isEnvReadOnly == true {
                return .failure(.message(String(localized: "环境变量渠道不可在界面删除，可点击测试验证连通性")))
            }
            currentDemo.removeAll { $0.id == id }; demoChannels = currentDemo; channels = currentDemo; lastError = nil
            return .success(())
        }
        return await sendMutatingRequest(id: id, trailingSegment: nil, method: "DELETE", timeout: Self.defaultTimeout, jsonBody: nil, fallbackError: String(localized: "删除失败"))
            .map { _, reqEpoch in
                if GatewayRuntimeState.shared.epoch == reqEpoch {
                    channels.removeAll { $0.id == id }
                    lastError = nil
                }
            }
    }

    // MARK: - 6. POST /api/v1/push/channels/{id}/test & POST /api/v1/push/channels/test

    public func testSavedChannel(id: String) async -> Result<Void, ExternalPushChannelActionError> {
        if AppSettings.shared.isDemoMode {
            try? await Task.sleep(nanoseconds: 400_000_000)
            lastError = nil
            return .success(())
        }
        return await sendMutatingRequest(id: id, trailingSegment: "test", method: "POST", timeout: Self.testTimeout, jsonBody: nil, fallbackError: String(localized: "发送失败"))
            .map { _, reqEpoch in
                if GatewayRuntimeState.shared.epoch == reqEpoch { lastError = nil }
            }
    }

    public func testDraftChannel(draft: ExternalPushChannelDraft) async -> Result<Void, ExternalPushChannelActionError> {
        if draft.isEnvReadOnly, let id = draft.existingChannel?.id, !id.isEmpty {
            return await testSavedChannel(id: id)
        }
        if AppSettings.shared.isDemoMode {
            try? await Task.sleep(nanoseconds: 400_000_000)
            return .success(())
        }
        let body = try? JSONSerialization.data(withJSONObject: draft.buildRequestDictionary(includeID: true))
        return await sendMutatingRequest(id: nil, trailingSegment: "test", method: "POST", timeout: Self.testTimeout, jsonBody: body, fallbackError: String(localized: "发送失败"))
            .map { _, reqEpoch in
                if GatewayRuntimeState.shared.epoch == reqEpoch { lastError = nil }
            }
    }

    // MARK: - Private Networking & Demo Helpers

    private func decodeChannelResult(
        _ res: Result<(Data, UInt64), ExternalPushChannelActionError>,
        appendOnly: Bool
    ) -> Result<ExternalPushChannel, ExternalPushChannelActionError> {
        res.flatMap { data, reqEpoch in
            do {
                let decoded = try JSONDecoder().decode(PushChannelSingleResponse.self, from: data)
                if GatewayRuntimeState.shared.epoch == reqEpoch {
                    if appendOnly { channels.append(decoded.channel); isSupported = true } else { replaceChannel(decoded.channel) }
                    lastError = nil
                }
                return .success(decoded.channel)
            } catch {
                return .failure(.message(error.localizedDescription))
            }
        }
    }

    private func sendMutatingRequest(
        id: String?, trailingSegment: String?, method: String,
        timeout: TimeInterval, jsonBody: Data?, fallbackError: String
    ) async -> Result<(Data, UInt64), ExternalPushChannelActionError> {
        guard let request = makeRequest(id: id, trailingSegment: trailingSegment, method: method, timeout: timeout, jsonBody: jsonBody) else {
            return .failure(.message(fallbackError))
        }
        let reqEpoch = GatewayRuntimeState.shared.epoch
        do {
            let (data, response) = try await NetworkTransport.shared.send(request: request)
            guard let http = response as? HTTPURLResponse else { return .failure(.message(fallbackError)) }
            if http.statusCode == 401 {
                APIClient.shared.postTokenRevokedIfCurrentEpoch(reqEpoch, url: request.url, data: data)
            }
            guard (200...299).contains(http.statusCode) else {
                return .failure(.message(extractErrorMessage(from: data, statusCode: http.statusCode, fallback: fallbackError)))
            }
            return .success((data, reqEpoch))
        } catch {
            return .failure(.message(error.localizedDescription))
        }
    }

    private func currentScopeKey() -> String {
        let settings = AppSettings.shared
        if settings.isDemoMode { return "demo" }
        guard settings.isPaired, let baseURL = settings.serverURL else { return "unpaired" }
        return "gw:\(GatewayRuntimeState.shared.epoch):\(baseURL.absoluteString)"
    }

    private func makeRequest(
        id: String?, trailingSegment: String?, method: String,
        timeout: TimeInterval, jsonBody: Data? = nil
    ) -> URLRequest? {
        let settings = AppSettings.shared
        guard settings.isPaired, let baseURL = settings.serverURL else { return nil }
        var endpoint = baseURL.appendingPathComponent("api/v1/push/channels")
        if let id, !id.isEmpty { endpoint = endpoint.appendingPathComponent(id) }
        if let trailingSegment, !trailingSegment.isEmpty { endpoint = endpoint.appendingPathComponent(trailingSegment) }
        var request = URLRequest(url: endpoint)
        request.httpMethod = method
        request.timeoutInterval = timeout
        request.cachePolicy = .reloadIgnoringLocalCacheData
        if let jsonBody {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = jsonBody
        }
        if let authTok = KeychainHelper.shared.read(key: .deviceToken) ?? settings.deviceToken, !authTok.isEmpty {
            request.setValue("Bearer \(authTok)", forHTTPHeaderField: "Authorization")
            request.setValue(authTok, forHTTPHeaderField: "x-device-token")
        }
        return request
    }

    private func extractErrorMessage(from data: Data, statusCode: Int, fallback: String) -> String {
        if !data.isEmpty, let decoded = try? JSONDecoder().decode(PushChannelErrorResponse.self, from: data) {
            let msg = (decoded.error ?? decoded.message ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if !msg.isEmpty { return msg }
        }
        if statusCode == 403 {
            return String(localized: "当前连接无权修改外部推送渠道，请确认已完成设备配对")
        }
        return "\(fallback) (HTTP \(statusCode))"
    }

    private func replaceChannel(_ updated: ExternalPushChannel) {
        if let idx = channels.firstIndex(where: { $0.id == updated.id }) { channels[idx] = updated } else { channels.append(updated) }
    }

    private func rollbackChannel(_ previous: ExternalPushChannel) {
        if let idx = channels.firstIndex(where: { $0.id == previous.id }) { channels[idx] = previous }
    }

    /// 演示模式下的本地渠道构造，严格复刻后端跨类型/换址清密语义。
    private func buildDemoChannel(id: String, draft: ExternalPushChannelDraft, existing: ExternalPushChannel?) -> ExternalPushChannel {
        let sameType = existing?.channelType == draft.type
        let trimmedURL = draft.url.trimmingCharacters(in: .whitespacesAndNewlines)
        let urlChanged = sameType && !trimmedURL.isEmpty
        let maskedURL = draft.type == .telegram ? "" : (!trimmedURL.isEmpty ? ExternalPushValidator.maskURLForDisplay(type: draft.type, rawURL: trimmedURL) : (sameType ? (existing?.urlMasked ?? "") : ""))
        let hasURL = draft.type != .telegram && (!trimmedURL.isEmpty || (sameType && (existing?.hasURL ?? false)))
        let hasSecret = draft.type.usesSigningSecret && (!draft.secret.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (!draft.clearSecret && !urlChanged && sameType && (existing?.hasSecret ?? false)))
        let hasBotToken = draft.type == .telegram && (!draft.botToken.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (!draft.clearBotToken && sameType && (existing?.hasBotToken ?? false)))
        let hasEncKey = draft.type == .bark && (!draft.encryptionKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || (!draft.clearEncryptionKey && !urlChanged && sameType && (existing?.hasEncryptionKey ?? false)))
        let group = draft.group.trimmingCharacters(in: .whitespacesAndNewlines)
        return ExternalPushChannel(
            id: id, type: draft.type.rawValue, name: draft.name.trimmingCharacters(in: .whitespacesAndNewlines),
            enabled: draft.enabled, source: "store", lang: ExternalPushLanguageOption.normalizeCode(draft.lang),
            events: ExternalPushValidator.eventsPayload(from: draft.selectedEvents),
            urlMasked: maskedURL, hasURL: hasURL, hasSecret: hasSecret, hasBotToken: hasBotToken,
            chatID: draft.type == .telegram ? draft.chatID.trimmingCharacters(in: .whitespacesAndNewlines) : "",
            hasEncryptionKey: hasEncKey,
            group: draft.type == .bark ? (group.isEmpty ? "Antigravity" : group) : "",
            iconURL: draft.type == .bark ? draft.iconURL.trimmingCharacters(in: .whitespacesAndNewlines) : "",
            autoRecall: draft.type == .bark ? draft.autoRecall : false,
            clickMode: draft.type == .bark ? draft.clickMode.rawValue : "auto",
            webBaseURL: draft.webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        )
    }
}
