import Foundation

public nonisolated enum GuestSharePatchResult: Sendable {
    case updated(GuestShareState)
    case elevatedConfirmationRequired(permissionMode: String)
}

public nonisolated struct GuestShareRenewResponse: Decodable, Sendable {
    public let share: GuestShareState
    public let resetToStrict: Bool

    private enum ExtraKeys: String, CodingKey {
        case reset_to_strict
        case resetToStrict
    }

    public init(share: GuestShareState, resetToStrict: Bool) {
        self.share = share
        self.resetToStrict = resetToStrict
    }

    public init(from decoder: Decoder) throws {
        self.share = try GuestShareState(from: decoder)
        let c = try decoder.container(keyedBy: ExtraKeys.self)
        self.resetToStrict = (try? c.decode(Bool.self, forKey: .reset_to_strict))
            ?? (try? c.decode(Bool.self, forKey: .resetToStrict))
            ?? false
    }
}

private nonisolated struct GuestShareLookupEnvelope: Decodable, Sendable {
    let share: GuestShareState?
}

private nonisolated struct GuestShareCreateRequest: Encodable, Sendable {
    let cascade_id: String
    let from_step_index: Int
    let from_turn_number: Int
    let ttl_seconds: Int
}

private nonisolated struct GuestSharePatchRequest: Encodable, Sendable {
    let mode: String
    let confirm_elevated_permission: Bool
    let fallback_to_strict: Bool
}

private nonisolated struct GuestShareRenewRequest: Encodable, Sendable {
    let ttl_seconds: Int
}

private nonisolated struct GuestShareConflictBody: Decodable, Sendable {
    let error: String?
    let permission_mode: String?
}

extension APIClient {
    private static func validatedGuestShareURL(
        baseURL: URL,
        shareId: String,
        trailingSegment: String? = nil
    ) throws -> URL {
        let cleanId = shareId.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !cleanId.isEmpty,
              cleanId != ".",
              cleanId != "..",
              cleanId.utf8.count <= 128,
              !cleanId.contains("/"),
              !cleanId.contains("\\"),
              !cleanId.contains("?"),
              !cleanId.contains("#"),
              !cleanId.contains("%"),
              cleanId.unicodeScalars.allSatisfy({ $0.value >= 0x21 && $0.value != 0x7F }) else {
            throw APIError.invalidURL
        }
        var url = baseURL
            .appendingPathComponent("api/v1/shares")
            .appendingPathComponent(cleanId)
        if let trailingSegment, !trailingSegment.isEmpty {
            url = url.appendingPathComponent(trailingSegment)
        }
        return url
    }

    /// Fetches the active or grace-paused guest share for `cascadeId`, if any.
    public func fetchGuestShare(cascadeId: String, baseURL: URL) async throws -> GuestShareState? {
        if await MainActor.run(body: { AppSettings.shared.isDemoMode }) {
            return await MainActor.run { DemoGuestShareStore.shared.share(for: cascadeId) }
        }
        let encodedCid = Self.encodeQueryValue(cascadeId)
        guard let url = URL(string: "/api/v1/shares?cascade_id=\(encodedCid)", relativeTo: baseURL) else {
            throw APIError.invalidURL
        }
        var req = URLRequest(url: url)
        req.httpMethod = "GET"
        req.timeoutInterval = 15
        let (data, response) = try await transport.send(request: req)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            if http.statusCode == 404 { return nil }
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        let env = try Self.sharedDecoder.decode(GuestShareLookupEnvelope.self, from: data)
        return env.share
    }

    /// Creates a new scoped guest share starting from `fromStepIndex` (default 2h, forces REQUEST_REVIEW).
    public func createGuestShare(
        cascadeId: String,
        fromStepIndex: Int,
        fromTurnNumber: Int,
        ttlSeconds: Int,
        baseURL: URL
    ) async throws -> GuestShareState {
        if await MainActor.run(body: { AppSettings.shared.isDemoMode }) {
            return await MainActor.run {
                DemoGuestShareStore.shared.create(
                    cascadeId: cascadeId,
                    fromStepIndex: fromStepIndex,
                    fromTurnNumber: fromTurnNumber,
                    ttlSeconds: ttlSeconds
                )
            }
        }
        let url = baseURL.appendingPathComponent("api/v1/shares")
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 20
        req.httpBody = try Self.sharedEncoder.encode(GuestShareCreateRequest(
            cascade_id: cascadeId,
            from_step_index: max(0, fromStepIndex),
            from_turn_number: max(0, fromTurnNumber),
            ttl_seconds: ttlSeconds
        ))
        let (data, response) = try await transport.send(request: req)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return try Self.sharedDecoder.decode(GuestShareState.self, from: data)
    }

    /// Switches an active share between `"collaborate"` and `"readonly"` on the same link.
    public func updateGuestShareMode(
        shareId: String,
        mode: String,
        confirmElevatedPermission: Bool = false,
        fallbackToStrict: Bool = false,
        baseURL: URL
    ) async throws -> GuestSharePatchResult {
        if await MainActor.run(body: { AppSettings.shared.isDemoMode }) {
            return await MainActor.run {
                DemoGuestShareStore.shared.setMode(
                    shareId: shareId,
                    mode: mode,
                    confirmElevated: confirmElevatedPermission,
                    fallbackToStrict: fallbackToStrict
                )
            }
        }
        let url = try Self.validatedGuestShareURL(baseURL: baseURL, shareId: shareId)
        var req = URLRequest(url: url)
        req.httpMethod = "PATCH"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 15
        req.httpBody = try Self.sharedEncoder.encode(GuestSharePatchRequest(
            mode: mode,
            confirm_elevated_permission: confirmElevatedPermission,
            fallback_to_strict: fallbackToStrict
        ))
        let (data, response) = try await transport.send(request: req)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        if http.statusCode == 409,
           let conflict = try? Self.sharedDecoder.decode(GuestShareConflictBody.self, from: data),
           conflict.error == "elevated_permission_confirmation_required" {
            return .elevatedConfirmationRequired(permissionMode: conflict.permission_mode ?? "auto")
        }
        guard (200...299).contains(http.statusCode) else {
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return .updated(try Self.sharedDecoder.decode(GuestShareState.self, from: data))
    }

    /// Renews an expired (within 12h grace) or active share for up to +2h (B1: auto-falls back to strict).
    public func renewGuestShare(
        shareId: String,
        ttlSeconds: Int = 7200,
        baseURL: URL
    ) async throws -> GuestShareRenewResponse {
        if await MainActor.run(body: { AppSettings.shared.isDemoMode }) {
            return await MainActor.run { DemoGuestShareStore.shared.renew(shareId: shareId, ttlSeconds: ttlSeconds) }
        }
        let url = try Self.validatedGuestShareURL(baseURL: baseURL, shareId: shareId, trailingSegment: "renew")
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 15
        req.httpBody = try Self.sharedEncoder.encode(GuestShareRenewRequest(ttl_seconds: ttlSeconds))
        let (data, response) = try await transport.send(request: req)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) else {
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
        return try Self.sharedDecoder.decode(GuestShareRenewResponse.self, from: data)
    }

    /// Permanently revokes a guest share and restores the conversation's original permission preset.
    public func revokeGuestShare(shareId: String, baseURL: URL) async throws {
        if await MainActor.run(body: { AppSettings.shared.isDemoMode }) {
            await MainActor.run { DemoGuestShareStore.shared.revoke(shareId: shareId) }
            return
        }
        let url = try Self.validatedGuestShareURL(baseURL: baseURL, shareId: shareId)
        var req = URLRequest(url: url)
        req.httpMethod = "DELETE"
        req.timeoutInterval = 15
        let (data, response) = try await transport.send(request: req)
        guard let http = response as? HTTPURLResponse else {
            throw APIError.networkError("Invalid response type")
        }
        guard (200...299).contains(http.statusCode) || http.statusCode == 404 else {
            let msg = Self.formattedServerErrorMessage(data: data, headers: http.allHeaderFields, statusCode: http.statusCode)
            throw APIError.serverError(statusCode: http.statusCode, message: msg)
        }
    }
}

/// Local in-memory store backing Offline Demo Mode so share UX can be experienced without a live gateway.
@MainActor
final class DemoGuestShareStore {
    static let shared = DemoGuestShareStore()
    private static let isoFormatter = ISO8601DateFormatter()
    private var sharesByCascade: [String: GuestShareState] = [:]

    func share(for cascadeId: String) -> GuestShareState? {
        sharesByCascade[cascadeId]
    }

    func create(cascadeId: String, fromStepIndex: Int, fromTurnNumber: Int, ttlSeconds: Int) -> GuestShareState {
        let ttl = min(21600, max(300, ttlSeconds))
        let exp = Self.isoFormatter.string(from: Date().addingTimeInterval(TimeInterval(ttl)))
        let sid = String(UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(12)).lowercased()
        let st = GuestShareState(
            shareId: sid,
            cascadeId: cascadeId,
            fromStepIndex: fromStepIndex,
            fromTurnNumber: fromTurnNumber,
            title: fromTurnNumber > 0
                ? String(localized: "共享对话 · 第 \(fromTurnNumber) 轮起", locale: AppUILanguage.westernDigitLocale)
                : String(localized: "共享对话"),
            mode: "collaborate",
            status: "active",
            permissionMode: "strict",
            shareUrl: "https://r-demo.tw2.multigravity.app/share#g=demo_\(sid)",
            expiresAt: exp,
            ttlSeconds: ttl,
            remainingSeconds: ttl,
            guestTurnCount: 0,
            maxGuestTurns: 30
        )
        sharesByCascade[cascadeId] = st
        return st
    }

    func setMode(shareId: String, mode: String, confirmElevated: Bool, fallbackToStrict: Bool) -> GuestSharePatchResult {
        guard let cur = sharesByCascade.values.first(where: { $0.shareId == shareId }) else {
            return .updated(create(cascadeId: "demo", fromStepIndex: 0, fromTurnNumber: 1, ttlSeconds: 7200))
        }
        var nextPerm = cur.normalizedPermissionMode
        if cur.isReadOnly && mode == "collaborate" && (nextPerm == "auto" || nextPerm == "turbo") {
            if fallbackToStrict {
                nextPerm = "strict"
            } else if !confirmElevated {
                return .elevatedConfirmationRequired(permissionMode: nextPerm)
            }
        }
        let next = GuestShareState(
            shareId: cur.shareId,
            cascadeId: cur.cascadeId,
            fromStepIndex: cur.fromStepIndex,
            fromTurnNumber: cur.fromTurnNumber,
            title: cur.title,
            mode: mode,
            status: cur.status,
            permissionMode: nextPerm,
            shareUrl: cur.shareUrl,
            expiresAt: cur.expiresAt,
            ttlSeconds: cur.ttlSeconds,
            remainingSeconds: cur.remainingSeconds,
            guestTurnCount: cur.guestTurnCount,
            maxGuestTurns: cur.maxGuestTurns
        )
        sharesByCascade[cur.cascadeId] = next
        return .updated(next)
    }

    func renew(shareId: String, ttlSeconds: Int) -> GuestShareRenewResponse {
        let ttl = min(21600, max(300, ttlSeconds))
        let exp = Self.isoFormatter.string(from: Date().addingTimeInterval(TimeInterval(ttl)))
        let cur = sharesByCascade.values.first(where: { $0.shareId == shareId })
        let wasElevated = cur?.normalizedPermissionMode == "auto" || cur?.normalizedPermissionMode == "turbo"
        let next = GuestShareState(
            shareId: cur?.shareId ?? shareId,
            cascadeId: cur?.cascadeId ?? "demo",
            fromStepIndex: cur?.fromStepIndex ?? 0,
            fromTurnNumber: cur?.fromTurnNumber,
            title: cur?.title,
            mode: cur?.mode ?? "collaborate",
            status: "active",
            permissionMode: "strict",
            shareUrl: cur?.shareUrl,
            expiresAt: exp,
            ttlSeconds: ttl,
            remainingSeconds: ttl,
            guestTurnCount: 0,
            maxGuestTurns: 30
        )
        sharesByCascade[next.cascadeId] = next
        return GuestShareRenewResponse(share: next, resetToStrict: wasElevated)
    }

    func revoke(shareId: String) {
        for (cid, sh) in sharesByCascade where sh.shareId == shareId {
            sharesByCascade.removeValue(forKey: cid)
        }
    }
}
