import Darwin
import Foundation
import Network
import os
import Security

nonisolated extension NetworkTransport {
    @concurrent
    func sendOverE2EEOnce(
        _ req: URLRequest,
        preferCellular: Bool,
        reqEpoch: UInt64,
        forceLegacyJSON: Bool = false,
        retriedClockSkew: Bool = false
    ) async throws -> (data: Data, response: URLResponse, outerStatus: Int?) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else {
            throw CancellationError()
        }
        let wrapped = try E2EECrypto.shared.wrapHTTPRequestDetailed(req, forceLegacyJSON: forceLegacyJSON)
        let hostForLimit = originalURL.host ?? ""
        let remainingCooldown = E2EECrypto.shared.remainingDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID)
        if remainingCooldown > 0 {
            let (synthData, synthHTTP) = E2EECrypto.shared.makeSyntheticDecryptRateLimitResponse(url: originalURL, remainingSeconds: remainingCooldown)
            return (synthData, decorateResponse(synthHTTP, url: originalURL, data: synthData, forcedCellular: preferCellular, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), 429)
        }
        let paceDelay = relayBurstPacer.reserveDelaySeconds(for: hostForLimit)
        if paceDelay > 0 {
            try await Task.sleep(nanoseconds: UInt64(paceDelay * 1_000_000_000))
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                throw CancellationError()
            }
        }
        var outerReq = wrapped.outerRequest
        CloudflareAccessAuth.applyHeaders(to: &outerReq)
        let (outerData, outerResp, usedCellular) = try await sendRaw(
            outerReq,
            preferCellular: preferCellular,
            isIdempotentOverride: Self.isIdempotentForTransientRetry(req)
        )
        guard let outerHTTP = outerResp as? HTTPURLResponse else {
            return (outerData, decorateResponse(outerResp, url: originalURL, data: outerData, forcedCellular: usedCellular, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), nil)
        }
        if outerHTTP.statusCode != 200 {
            if outerHTTP.statusCode == 429 && E2EECrypto.isDecryptRateLimitedResponse(statusCode: 429, response: outerHTTP, data: outerData) {
                let retrySec = E2EECrypto.parseRetryAfterSeconds(from: outerHTTP)
                E2EECrypto.shared.recordDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID, retryAfterSeconds: retrySec)
            }
            if !retriedClockSkew,
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerHTTP.statusCode, data: outerData) {
                E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                return try await sendOverE2EEOnce(
                    req,
                    preferCellular: preferCellular,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: forceLegacyJSON,
                    retriedClockSkew: true
                )
            }
            if wrapped.usedBinaryFrame && !forceLegacyJSON && GatewayRuntimeState.shared.epoch == reqEpoch && Self.isInvalidInnerRequestError(statusCode: outerHTTP.statusCode, data: outerData) {
                if let host = originalURL.host {
                    E2EECrypto.shared.clearHostBinaryRequestSupport(host)
                }
                return try await sendOverE2EEOnce(
                    req,
                    preferCellular: preferCellular,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: true,
                    retriedClockSkew: retriedClockSkew
                )
            }
            return (outerData, decorateResponse(outerHTTP, url: originalURL, data: outerData, forcedCellular: usedCellular, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), outerHTTP.statusCode)
        }
        if GatewayRuntimeState.shared.epoch == reqEpoch {
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
        }
        let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
            encData: outerData,
            originalURL: originalURL,
            deviceID: wrapped.deviceID,
            key: wrapped.key
        )
        return (innerData, decorateResponse(innerResp, url: originalURL, forcedCellular: usedCellular, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch), 200)
    }

    /// When on Wi-Fi and a public relay fails or returns 502/503/429, prefer switching to local LAN
    /// directly instead of spending seconds migrating across remote VPS pool nodes or throttling over relay.
    func tryLanFastFallback(for req: URLRequest, reqEpoch: UInt64, forceProbe: Bool = true) async -> (Data, URLResponse)? {
        guard !isCellular && isWifi, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
        guard let origHost = req.url?.host, !Self.isLocalOrPrivateHost(origHost) else { return nil }
        let switched = await ConnectionManager.shared.probeLanFastIfNeeded(force: forceProbe, timeout: 0.65)
        guard GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
        let lanBase: URL? = await MainActor.run {
            guard GatewayRuntimeState.shared.epoch == reqEpoch else { return nil }
            guard let lanStr = AppSettings.shared.lanServerURL?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !lanStr.isEmpty,
                  let normalized = AppSettings.normalize(raw: lanStr),
                  Self.isLanOnlyHost(normalized.host ?? "") else {
                return nil
            }
            if switched { return normalized }
            // Also use LAN if another concurrent caller just elected LAN a moment ago.
            if let active = AppSettings.shared.activeServerURL,
               let activeURL = AppSettings.normalize(raw: active),
               Self.isLanOnlyHost(activeURL.host ?? "") {
                return activeURL
            }
            return nil
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch,
              let lanBase,
              let lanReq = Self.rewrittenRequest(req, toBaseURL: lanBase) else {
            return nil
        }
        do {
            let (data, response, usedCellular) = try await sendRaw(lanReq, preferCellular: false)
            return (data, decorateResponse(response, url: lanReq.url, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(lanReq), requestEpoch: reqEpoch))
        } catch {
            return nil
        }
    }

    /// Sends an E2EE request with transparent recovery for relay-layer failures (`503 gateway_offline`,
    /// `502 gateway_unreachable`, `429 tunnel_busy`, or transient pre-response transport drops) so
    /// recoverable glitches heal silently without popping spurious errors in the UI.
    @concurrent
    func sendOverE2EE(_ req: URLRequest, preferCellular: Bool, reqEpoch: UInt64) async throws -> (Data, URLResponse) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }

        let firstResult: (data: Data, response: URLResponse, outerStatus: Int?)
        do {
            firstResult = try await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
        } catch {
            guard !Task.isCancelled,
                  GatewayRuntimeState.shared.epoch == reqEpoch,
                  Self.isRetryableTransportError(error),
                  Self.isIdempotentForTransientRetry(req) else {
                if !Task.isCancelled && Self.isRetryableTransportError(error) {
                    Task { @MainActor in ConnectionManager.shared.recordTransportFailure(for: originalURL, reqEpoch: reqEpoch) }
                }
                throw error
            }
            if let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch) {
                return lanRes
            }
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase) {
                let retried = try await sendOverE2EEOnce(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch)
                return (retried.data, retried.response)
            }
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                throw CancellationError()
            }
            do {
                let retried = try await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
                return (retried.data, retried.response)
            } catch {
                if !Task.isCancelled && Self.isRetryableTransportError(error) {
                    Task { @MainActor in ConnectionManager.shared.recordTransportFailure(for: originalURL, reqEpoch: reqEpoch) }
                }
                throw error
            }
        }

        guard let outerStatus = firstResult.outerStatus, outerStatus != 200 else {
            Task { @MainActor in ConnectionManager.shared.recordTransportSuccess(for: originalURL, reqEpoch: reqEpoch) }
            return (firstResult.data, firstResult.response)
        }

        let firstHeaders = (firstResult.response as? HTTPURLResponse)?.allHeaderFields
        let classification = Self.isOuterRelayRetryableStatus(outerStatus, headers: firstHeaders, data: firstResult.data)
        let canRetry = classification.retryable && (classification.preGateway || Self.isIdempotentForTransientRetry(req))
        guard canRetry, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            return (firstResult.data, firstResult.response)
        }

        // On Wi-Fi, if the cloud relay/tunnel returned 502/503/530 (or relay-layer 429 backpressure),
        // prefer local LAN directly. Use non-forced probe on 429 so remote Wi-Fi respects the 30s cooldown.
        if outerStatus == 503 || outerStatus == 502 || outerStatus == 530 {
            if let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch, forceProbe: true) {
                return lanRes
            }
        } else if outerStatus == 429 {
            relayBurstPacer.recordThrottle(host: originalURL.host ?? "")
            if classification.preGateway,
               let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch, forceProbe: false) {
                return lanRes
            }
        }

        var latest = firstResult
        var latestStatus = outerStatus

        // 1. Transient 429 backpressure (`tunnel_rate_limited` / `tunnel_ip_busy` / `tunnel_busy` / `e2ee_rpc_busy`):
        //    retry with jittered backoff + per-host adaptive pacing so unbundled Vite/Next ESM waterfalls survive legacy relays.
        if latestStatus == 429 {
            for attempt in 0..<Self.maxTransientRateLimitRetries {
                let retryAfterHdr = (latest.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Retry-After")
                let backoff = Self.transientRateLimitBackoffSeconds(attempt: attempt, retryAfterHeader: retryAfterHdr)
                try await Task.sleep(nanoseconds: UInt64(backoff * 1_000_000_000))
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
                    return (latest.data, latest.response)
                }
                guard let retried = try? await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch) else {
                    break
                }
                latest = retried
                if retried.outerStatus == 200 {
                    Task { @MainActor in ConnectionManager.shared.recordTransportSuccess(for: originalURL, reqEpoch: reqEpoch) }
                    return (retried.data, retried.response)
                }
                guard let nextStatus = retried.outerStatus else {
                    break
                }
                latestStatus = nextStatus
                if nextStatus != 429 {
                    break
                }
                let nextHeaders = (retried.response as? HTTPURLResponse)?.allHeaderFields
                let nextClass = Self.isOuterRelayRetryableStatus(nextStatus, headers: nextHeaders, data: retried.data)
                guard nextClass.retryable && (nextClass.preGateway || Self.isIdempotentForTransientRetry(req)) else {
                    break
                }
                relayBurstPacer.recordThrottle(host: originalURL.host ?? "")
            }
        } else if latestStatus != 503 && latestStatus != 530 {
            // 1b. Fast same-node retry for 502/edge blips (immediately rotates onto a healthy yamux slot).
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (latest.data, latest.response)
            }
            if let attempt = try? await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                latest = attempt
                if attempt.outerStatus == 200 {
                    return (attempt.data, attempt.response)
                }
                if let nextStatus = attempt.outerStatus {
                    latestStatus = nextStatus
                }
            }
        }

        // 2. Stale-relay/tunnel migration via /api/relay/pool (e.g. gateway moved from legacy CF or lax-cf to jp1-direct).
        if (latestStatus == 503 || latestStatus == 502 || latestStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase),
               let migrated = try? await sendOverE2EEOnce(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                if migrated.outerStatus == 200 {
                    return (migrated.data, migrated.response)
                }
                latest = migrated
            } else if latestStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                // Gateway is still assigned to this relay node (brief tunnel reconnect window); retry once.
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await sendOverE2EEOnce(req, preferCellular: preferCellular, reqEpoch: reqEpoch) {
                    latest = healed
                }
            }
        }

        return (latest.data, latest.response)
    }

    /// Streams an E2EE-encrypted file upload (`POST /api/v1/e2ee/rpc`) through a dedicated streaming
    /// uploader with long resource timeouts, real chunk-level progress (0...0.95), automatic `req-bin2`
    /// fallback for older gateways, and transparent retry/failover on transient drops or relay 502/503/429.
    @concurrent
    public func uploadOverE2EE(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)?,
        streamUpload: @escaping @Sendable (URLRequest, URL, (@Sendable (Double) -> Void)?) async throws -> (Data, URLResponse)
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        return try await uploadOverE2EEInternal(
            request: request,
            fileURL: fileURL,
            reqEpoch: reqEpoch,
            forceLegacyJSON: false,
            onProgress: onProgress,
            streamUpload: streamUpload
        )
    }

    @concurrent
    func uploadOverE2EEInternal(
        request: URLRequest,
        fileURL: URL,
        reqEpoch: UInt64,
        forceLegacyJSON: Bool,
        retriedClockSkew: Bool = false,
        retriedFreshEnvelope: Bool = false,
        onProgress: (@Sendable (Double) -> Void)?,
        streamUpload: @escaping @Sendable (URLRequest, URL, (@Sendable (Double) -> Void)?) async throws -> (Data, URLResponse)
    ) async throws -> (Data, URLResponse) {
        guard let originalURL = request.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch,
              !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(originalURL) else {
            throw CancellationError()
        }

        let wrapped = try E2EECrypto.shared.wrapFileUploadToTempFile(
            request,
            fileURL: fileURL,
            forceLegacyJSON: forceLegacyJSON
        )
        defer { try? FileManager.default.removeItem(at: wrapped.tempFileURL) }

        let hostForLimit = originalURL.host ?? ""
        let remainingUploadCooldown = E2EECrypto.shared.remainingDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID)
        if remainingUploadCooldown > 0 {
            let (synthData, synthHTTP) = E2EECrypto.shared.makeSyntheticDecryptRateLimitResponse(url: originalURL, remainingSeconds: remainingUploadCooldown)
            return (synthData, decorateResponse(synthHTTP, url: originalURL, data: synthData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch))
        }

        func attempt(_ outerReq: URLRequest) async throws -> (data: Data, response: URLResponse, outerStatus: Int?) {
            var preparedOuter = outerReq
            CloudflareAccessAuth.applyHeaders(to: &preparedOuter)
            let (outerData, outerResp) = try await streamUpload(preparedOuter, wrapped.tempFileURL, onProgress)
            guard let outerHTTP = outerResp as? HTTPURLResponse else {
                return (outerData, decorateResponse(outerResp, url: originalURL, data: outerData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), nil)
            }
            if outerHTTP.statusCode != 200 {
                if outerHTTP.statusCode == 429 && E2EECrypto.isDecryptRateLimitedResponse(statusCode: 429, response: outerHTTP, data: outerData) {
                    let retrySec = E2EECrypto.parseRetryAfterSeconds(from: outerHTTP)
                    E2EECrypto.shared.recordDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID, retryAfterSeconds: retrySec)
                }
                return (outerData, decorateResponse(outerHTTP, url: originalURL, data: outerData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch), outerHTTP.statusCode)
            }
            if GatewayRuntimeState.shared.epoch == reqEpoch {
                E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: outerReq.url ?? originalURL)
            }
            let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
                encData: outerData,
                originalURL: originalURL,
                deviceID: wrapped.deviceID,
                key: wrapped.key
            )
            onProgress?(0.95)
            return (innerData, decorateResponse(innerResp, url: originalURL, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch), 200)
        }

        let firstResult: (data: Data, response: URLResponse, outerStatus: Int?)
        do {
            firstResult = try await attempt(wrapped.outerRequest)
        } catch {
            guard !Task.isCancelled, !retriedFreshEnvelope, GatewayRuntimeState.shared.epoch == reqEpoch, Self.isRetryableTransportError(error) else {
                throw error
            }
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(request, toBaseURL: migratedBase) {
                return try await uploadOverE2EEInternal(
                    request: migratedReq,
                    fileURL: fileURL,
                    reqEpoch: reqEpoch,
                    forceLegacyJSON: forceLegacyJSON,
                    retriedClockSkew: retriedClockSkew,
                    retriedFreshEnvelope: true,
                    onProgress: onProgress,
                    streamUpload: streamUpload
                )
            }
            try await Task.sleep(nanoseconds: 300_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                throw CancellationError()
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        guard let outerStatus = firstResult.outerStatus, outerStatus != 200 else {
            return (firstResult.data, firstResult.response)
        }

        if !retriedClockSkew,
           GatewayRuntimeState.shared.epoch == reqEpoch,
           let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerStatus, data: firstResult.data) {
            E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: true,
                retriedFreshEnvelope: retriedFreshEnvelope,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        if !retriedFreshEnvelope && GatewayRuntimeState.shared.epoch == reqEpoch && E2EECrypto.isReplayDetectedError(statusCode: outerStatus, data: firstResult.data) {
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        if wrapped.usedBinaryFrame && !forceLegacyJSON && GatewayRuntimeState.shared.epoch == reqEpoch && Self.isInvalidInnerRequestError(statusCode: outerStatus, data: firstResult.data) {
            if let host = originalURL.host {
                E2EECrypto.shared.clearHostBinaryRequestSupport(host)
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: true,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: retriedFreshEnvelope,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        let firstUploadHeaders = (firstResult.response as? HTTPURLResponse)?.allHeaderFields
        let classification = Self.isOuterRelayRetryableStatus(outerStatus, headers: firstUploadHeaders, data: firstResult.data)
        guard classification.retryable, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            return (firstResult.data, firstResult.response)
        }

        // For non-preGateway blips (e.g. 502 or e2ee_rpc_busy where gateway might have already recorded req_id), re-wrap with a fresh req_id.
        if !classification.preGateway && !retriedFreshEnvelope {
            let delaySec: TimeInterval = (outerStatus == 429)
                ? Self.transientRateLimitBackoffSeconds(
                    attempt: 0,
                    retryAfterHeader: (firstResult.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Retry-After")
                )
                : 0.25
            try await Task.sleep(nanoseconds: UInt64(delaySec * 1_000_000_000))
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (firstResult.data, firstResult.response)
            }
            return try await uploadOverE2EEInternal(
                request: request,
                fileURL: fileURL,
                reqEpoch: reqEpoch,
                forceLegacyJSON: forceLegacyJSON,
                retriedClockSkew: retriedClockSkew,
                retriedFreshEnvelope: true,
                onProgress: onProgress,
                streamUpload: streamUpload
            )
        }

        var latest = firstResult
        var latestStatus = outerStatus

        // 1. Fast same-node retries for transient 429 backpressure (preGateway; never reached mgy replay cache).
        if latestStatus == 429 {
            relayBurstPacer.recordThrottle(host: hostForLimit)
            for attemptIndex in 0..<Self.maxTransientRateLimitRetries {
                let retryAfterHdr = (latest.response as? HTTPURLResponse)?.value(forHTTPHeaderField: "Retry-After")
                let backoff = Self.transientRateLimitBackoffSeconds(attempt: attemptIndex, retryAfterHeader: retryAfterHdr)
                try await Task.sleep(nanoseconds: UInt64(backoff * 1_000_000_000))
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
                    return (latest.data, latest.response)
                }
                guard let retried = try? await attempt(wrapped.outerRequest) else {
                    break
                }
                latest = retried
                if retried.outerStatus == 200 {
                    return (retried.data, retried.response)
                }
                guard let nextStatus = retried.outerStatus else {
                    break
                }
                latestStatus = nextStatus
                if nextStatus != 429 {
                    break
                }
                let nextHeaders = (retried.response as? HTTPURLResponse)?.allHeaderFields
                let nextClass = Self.isOuterRelayRetryableStatus(nextStatus, headers: nextHeaders, data: retried.data)
                guard nextClass.retryable && nextClass.preGateway else {
                    break
                }
                relayBurstPacer.recordThrottle(host: hostForLimit)
            }
        } else if latestStatus != 503 && latestStatus != 530 {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (latest.data, latest.response)
            }
            if let retried = try? await attempt(wrapped.outerRequest) {
                latest = retried
                if retried.outerStatus == 200 {
                    return (retried.data, retried.response)
                }
                if let nextStatus = retried.outerStatus {
                    latestStatus = nextStatus
                }
            }
        }

        // 2. Stale-relay/tunnel migration via /api/relay/pool or brief 503 reconnect retry.
        if (latestStatus == 503 || latestStatus == 502 || latestStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(wrapped.outerRequest, toBaseURL: migratedBase),
               let migrated = try? await attempt(migratedReq) {
                if migrated.outerStatus == 200 {
                    return (migrated.data, migrated.response)
                }
                latest = migrated
            } else if latestStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await attempt(wrapped.outerRequest) {
                    latest = healed
                }
            }
        }

        return (latest.data, latest.response)
    }

    /// Sends a request using URLSession, except cleartext HTTP to Tailscale private tunnel nodes
    /// which App Transport Security blocks. Cleartext HTTP to public internet hosts is rejected.
    /// Requests targeting E2EE relay hosts are transparently wrapped inside AES-256-GCM envelopes.
    @concurrent
    public func send(request: URLRequest, preferCellular: Bool = false) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        if let url = req.url {
            if url.scheme?.lowercased() == "http" {
                let host = url.host ?? ""
                guard Self.isLocalOrPrivateHost(host) else {
                    throw URLError(.appTransportSecurityRequiresSecureConnection)
                }
            }
            let path = url.path
            let isUnscopedUtilityPath = (path == "/healthz" || path.hasPrefix("/api/v1/auth/pair") || path.hasPrefix("/api/v1/e2ee/pair"))
            if !isUnscopedUtilityPath && GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) {
                throw CancellationError()
            }
        }
        let isConfiguredOrigin = Self.isConfiguredGatewayOrigin(req.url)
        if isConfiguredOrigin && req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           let reqURL = req.url,
           !Self.isUnauthenticatedProbePath(reqURL.path),
           isConfiguredOrigin {
            if req.value(forHTTPHeaderField: "Authorization") == nil {
                req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
        }

        if (isConfiguredOrigin || Self.hasAuthCredentials(req)) && E2EECrypto.shared.requiresEncryption(url: req.url) {
            guard E2EECrypto.shared.isReady else {
                throw E2EEError.missingCredentials
            }
            do {
                return try await sendOverE2EE(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
            } catch {
                if (error as? URLError)?.code == .timedOut {
                    let path = req.url?.path ?? "?"
                    let host = req.url?.host ?? "?"
                    DiagnosticLogStore.shared.record(
                        tag: "Transport",
                        message: "E2EE timeout \(req.httpMethod ?? "GET") \(path) host=\(host) timeout=\(Int(req.timeoutInterval))s",
                        level: "ERROR"
                    )
                }
                throw error
            }
        }

        let (data, response, usedCellular): (Data, URLResponse, Bool)
        do {
            CloudflareAccessAuth.applyHeaders(to: &req)
            (data, response, usedCellular) = try await sendRaw(req, preferCellular: preferCellular)
        } catch {
            if (error as? URLError)?.code == .timedOut {
                let path = req.url?.path ?? "?"
                let host = req.url?.host ?? "?"
                DiagnosticLogStore.shared.record(
                    tag: "Transport",
                    message: "HTTP timeout \(req.httpMethod ?? "GET") \(path) host=\(host) timeout=\(Int(req.timeoutInterval))s",
                    level: "ERROR"
                )
            }
            throw error
        }
        // Auto-recover if a custom relay domain enforces E2EE with HTTP 426 Upgrade Required
        if let http = response as? HTTPURLResponse,
           http.statusCode == 426,
           isConfiguredOrigin,
           E2EECrypto.shared.isReady,
           let host = req.url?.host,
           !Self.isLocalOrPrivateHost(host),
           req.url?.path.hasPrefix("/api/v1/e2ee/") != true {
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                return (data, decorateResponse(response, url: req.url, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
            }
            E2EECrypto.shared.markHostRequiresE2EE(host)
            return try await sendOverE2EE(req, preferCellular: preferCellular, reqEpoch: reqEpoch)
        }
        // Auto-migrate if a legacy cloud/tunnel endpoint returns 502/503/530 (e.g. Cloudflare Tunnel 1033 after
        // legacy CF retirement) while local LAN or an E2EE relay pool node is live
        // (never treat a gateway-generated 503 upstream_not_connected as an offline relay node).
        if let http = response as? HTTPURLResponse,
           (http.statusCode == 503 || http.statusCode == 530 || (http.statusCode == 502 && Self.isIdempotentForTransientRetry(req))),
           !Self.isGatewayUpstreamUnavailableResponse(statusCode: http.statusCode, headers: http.allHeaderFields, data: data),
           GatewayRuntimeState.shared.epoch == reqEpoch,
           let reqURL = req.url,
           reqURL.path != "/healthz",
           !reqURL.path.hasPrefix("/api/v1/e2ee/"),
           isConfiguredOrigin,
           let host = reqURL.host,
           !Self.isLocalOrPrivateHost(host) {
            if let lanRes = await tryLanFastFallback(for: req, reqEpoch: reqEpoch) {
                DiagnosticLogStore.shared.record(tag: "Transport", message: "HTTP \(http.statusCode) on \(host) -> fast fallback to LAN")
                return lanRes
            }
            if E2EECrypto.shared.isReady,
               let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: reqURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase) {
                DiagnosticLogStore.shared.record(tag: "Transport", message: "HTTP \(http.statusCode) on \(host) -> migrated to \(migratedBase.host ?? "?")")
                if E2EECrypto.shared.requiresEncryption(url: migratedReq.url) {
                    guard E2EECrypto.shared.isReady else {
                        throw E2EEError.missingCredentials
                    }
                    return try await sendOverE2EE(migratedReq, preferCellular: preferCellular, reqEpoch: reqEpoch)
                }
                let (mData, mResp, mCell) = try await sendRaw(migratedReq, preferCellular: preferCellular)
                return (mData, decorateResponse(mResp, url: migratedReq.url, forcedCellular: mCell, authenticatedRequest: Self.hasAuthCredentials(migratedReq), requestEpoch: reqEpoch))
            }
        }
        return (data, decorateResponse(response, url: req.url, data: data, forcedCellular: usedCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    /// Sends a side-effect-free request using an explicit `GatewayRequestContext` (for background multi-gateway
    /// summary probes, cross-gateway push token sync, and lock-screen quick approvals).
    /// Never reads or mutates global active gateway credentials, active URLs, or 401 revocation broadcasts.
    @concurrent
    public func send(
        request: URLRequest,
        context: GatewayRequestContext,
        preferCellular: Bool = false
    ) async throws -> (Data, URLResponse) {
        var req = request
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        if originalURL.scheme?.lowercased() == "http" {
            let host = originalURL.host ?? ""
            guard Self.isLocalOrPrivateHost(host) else {
                throw URLError(.appTransportSecurityRequiresSecureConnection)
            }
        }
        if req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = context.deviceToken, !token.isEmpty, !Self.isUnauthenticatedProbePath(originalURL.path) {
            if req.value(forHTTPHeaderField: "Authorization") == nil {
                req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            }
        }

        func sendContextE2EEOnce(forceLegacyJSON: Bool, retriedClockSkew: Bool = false) async throws -> (Data, URLResponse) {
            let wrapped = try E2EECrypto.shared.wrapHTTPRequestDetailed(
                req,
                context: context,
                forceLegacyJSON: forceLegacyJSON
            )
            let hostForLimit = originalURL.host ?? ""
            let remainingCtxCooldown = E2EECrypto.shared.remainingDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID)
            if remainingCtxCooldown > 0 {
                return E2EECrypto.shared.makeSyntheticDecryptRateLimitResponse(url: originalURL, remainingSeconds: remainingCtxCooldown)
            }
            var outerReq = wrapped.outerRequest
            CloudflareAccessAuth.applyHeaders(to: &outerReq, context: context)
            let (outerData, outerResp, _) = try await sendRaw(
                outerReq,
                preferCellular: preferCellular,
                isIdempotentOverride: Self.isIdempotentForTransientRetry(req)
            )
            guard let outerHTTP = outerResp as? HTTPURLResponse else {
                return (outerData, outerResp)
            }
            if outerHTTP.statusCode != 200 {
                if outerHTTP.statusCode == 429 && E2EECrypto.isDecryptRateLimitedResponse(statusCode: 429, response: outerHTTP, data: outerData) {
                    let retrySec = E2EECrypto.parseRetryAfterSeconds(from: outerHTTP)
                    E2EECrypto.shared.recordDecryptRateLimit(host: hostForLimit, deviceID: wrapped.deviceID, retryAfterSeconds: retrySec)
                }
                if !retriedClockSkew,
                   let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: outerHTTP.statusCode, data: outerData) {
                    E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                    return try await sendContextE2EEOnce(forceLegacyJSON: forceLegacyJSON, retriedClockSkew: true)
                }
                if wrapped.usedBinaryFrame && !forceLegacyJSON && Self.isInvalidInnerRequestError(statusCode: outerHTTP.statusCode, data: outerData) {
                    if let host = originalURL.host {
                        E2EECrypto.shared.clearHostBinaryRequestSupport(host)
                    }
                    return try await sendContextE2EEOnce(forceLegacyJSON: true, retriedClockSkew: retriedClockSkew)
                }
                return (outerData, outerHTTP)
            }
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
            let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
                encData: outerData,
                originalURL: originalURL,
                deviceID: wrapped.deviceID,
                key: wrapped.key
            )
            if (200...299).contains(innerResp.statusCode),
               !Self.isExcludedEndpointHealPath(originalURL.path) {
                if let rawCloud = innerResp.value(forHTTPHeaderField: "X-Antigravity-Cloud-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !rawCloud.isEmpty,
                   Self.isValidAdvertisedCloudURL(rawCloud, trustedByE2EE: true) {
                    let profileId = context.profileId
                    Task { @MainActor in
                        GatewayProfileStore.shared.updateCloudURL(profileId: profileId, cloudURL: rawCloud)
                    }
                }
                if let rawLan = innerResp.value(forHTTPHeaderField: "X-Antigravity-Lan-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !rawLan.isEmpty,
                   Self.isValidAdvertisedLanURL(rawLan) {
                    let profileId = context.profileId
                    Task { @MainActor in
                        GatewayProfileStore.shared.updateLanURL(profileId: profileId, lanURL: rawLan)
                    }
                }
            }
            return (innerData, innerResp)
        }

        if context.requiresEncryption(url: originalURL) {
            guard context.isE2EEReady else {
                throw E2EEError.missingCredentials
            }
            return try await sendContextE2EEOnce(forceLegacyJSON: false)
        }

        CloudflareAccessAuth.applyHeaders(to: &req, context: context)
        let (data, response, _) = try await sendRaw(req, preferCellular: preferCellular)
        if let http = response as? HTTPURLResponse {
            if http.statusCode == 426,
               context.isE2EEReady,
               let host = originalURL.host,
               !Self.isLocalOrPrivateHost(host),
               !originalURL.path.hasPrefix("/api/v1/e2ee/") {
                let profileId = context.profileId
                Task { @MainActor in
                    GatewayProfileStore.shared.markE2EEHost(profileId: profileId, host: host)
                }
                return try await sendContextE2EEOnce(forceLegacyJSON: false)
            }
            let cleanHost = Self.extractHost(from: originalURL.host ?? "")
            let isUntrustedRelayHost = !cleanHost.isEmpty
                && !Self.isLocalOrPrivateHost(cleanHost)
                && (cleanHost.hasPrefix("r-") || context.e2eeRequiredHosts.contains(cleanHost) || E2EECrypto.shared.isRelayHost(cleanHost))
            if (200...299).contains(http.statusCode),
               !Self.isExcludedEndpointHealPath(originalURL.path),
               Self.hasAuthCredentials(req),
               !isUntrustedRelayHost,
               let rawLan = http.value(forHTTPHeaderField: "X-Antigravity-Lan-URL")?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawLan.isEmpty,
               Self.isValidAdvertisedLanURL(rawLan) {
                let profileId = context.profileId
                Task { @MainActor in
                    GatewayProfileStore.shared.updateLanURL(profileId: profileId, lanURL: rawLan)
                }
            }
        }
        return (data, response)
    }

    /// Downloads a file to a temporary URL, transparently handling E2EE relay encryption
    /// (`POST /api/v1/e2ee/rpc`) with `HTTP 426 e2ee_required` auto-recovery, Tailscale
    /// cleartext ATS bypass, streaming progress updates, and Swift Task cancellation.
    @concurrent
    public func download(
        request: URLRequest,
        allowE2EE: Bool? = nil,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)? = nil
    ) async throws -> (URL, HTTPURLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        if let url = req.url {
            if url.scheme?.lowercased() == "http" {
                let host = url.host ?? ""
                guard Self.isLocalOrPrivateHost(host) else {
                    throw URLError(.appTransportSecurityRequiresSecureConnection)
                }
            }
            if GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) {
                throw CancellationError()
            }
        }
        let isConfiguredOrigin = Self.isConfiguredGatewayOrigin(req.url)
        if isConfiguredOrigin && req.value(forHTTPHeaderField: "Accept-Language") == nil {
            req.setValue(DeviceTitleTargetLanguage.current().bcp47Tag, forHTTPHeaderField: "Accept-Language")
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           let reqURL = req.url,
           !Self.isUnauthenticatedProbePath(reqURL.path),
           isConfiguredOrigin,
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let useE2EE = (allowE2EE ?? isConfiguredOrigin) && isConfiguredOrigin
        if (isConfiguredOrigin || Self.hasAuthCredentials(req)) && E2EECrypto.shared.requiresEncryption(url: req.url) {
            guard allowE2EE != false, E2EECrypto.shared.isReady else {
                throw E2EEError.missingCredentials
            }
            return try await downloadOverE2EE(req, reqEpoch: reqEpoch, onProgress: onProgress)
        }

        if Self.requiresCleartextATSBypass(req.url) {
            return try await downloadCleartextHTTP(request: req, reqEpoch: reqEpoch, onProgress: onProgress)
        }

        CloudflareAccessAuth.applyHeaders(to: &req)
        let (tempURL, httpResp) = try await downloadViaURLSession(req, onProgress: onProgress)
        // Auto-recover if a custom relay domain enforces E2EE with HTTP 426 Upgrade Required
        if useE2EE,
           httpResp.statusCode == 426,
           GatewayRuntimeState.shared.epoch == reqEpoch,
           E2EECrypto.shared.isReady,
           let host = req.url?.host,
           !Self.isLocalOrPrivateHost(host),
           req.url?.path.hasPrefix("/api/v1/e2ee/") != true {
            try? FileManager.default.removeItem(at: tempURL)
            E2EECrypto.shared.markHostRequiresE2EE(host)
            return try await downloadOverE2EE(req, reqEpoch: reqEpoch, onProgress: onProgress)
        }
        let errPreview: Data? = (200...299).contains(httpResp.statusCode) ? nil : Self.readBoundedFilePrefix(at: tempURL, maxBytes: 2048)
        let decorated = (decorateResponse(httpResp, url: req.url, data: errPreview, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch) as? HTTPURLResponse) ?? httpResp
        return (tempURL, decorated)
    }

    /// Reads at most `maxBytes` from a temporary file without loading large error responses into memory.
    public static func readBoundedFilePrefix(at url: URL, maxBytes: Int = 4096) -> Data? {
        guard maxBytes > 0, let handle = try? FileHandle(forReadingFrom: url) else {
            return nil
        }
        defer { try? handle.close() }
        return try? handle.read(upToCount: maxBytes)
    }

    @concurrent
    func downloadOverE2EEOnce(
        _ req: URLRequest,
        reqEpoch: UInt64,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?,
        retriedClockSkew: Bool = false
    ) async throws -> (fileURL: URL, response: HTTPURLResponse, outerStatus: Int) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        guard GatewayRuntimeState.shared.epoch == reqEpoch else {
            throw CancellationError()
        }
        let (rawOuterReq, deviceID, key) = try E2EECrypto.shared.wrapHTTPRequest(req)
        let hostForLimit = originalURL.host ?? ""
        let remainingDlCooldown = E2EECrypto.shared.remainingDecryptRateLimit(host: hostForLimit, deviceID: deviceID)
        if remainingDlCooldown > 0 {
            let (synthData, synthHTTP) = E2EECrypto.shared.makeSyntheticDecryptRateLimitResponse(url: originalURL, remainingSeconds: remainingDlCooldown)
            let tempURL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
            try synthData.write(to: tempURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            let decorated = (decorateResponse(synthHTTP, url: originalURL, data: synthData, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch) as? HTTPURLResponse) ?? synthHTTP
            return (tempURL, decorated, 429)
        }
        var outerReq = rawOuterReq
        CloudflareAccessAuth.applyHeaders(to: &outerReq)
        let (tempEncURL, outerHTTP) = try await downloadViaURLSession(outerReq, onProgress: onProgress)
        if outerHTTP.statusCode != 200 {
            let errPreview = Self.readBoundedFilePrefix(at: tempEncURL, maxBytes: 2048)
            if outerHTTP.statusCode == 429 && E2EECrypto.isDecryptRateLimitedResponse(statusCode: 429, response: outerHTTP, data: errPreview) {
                let retrySec = E2EECrypto.parseRetryAfterSeconds(from: outerHTTP)
                E2EECrypto.shared.recordDecryptRateLimit(host: hostForLimit, deviceID: deviceID, retryAfterSeconds: retrySec)
            }
            if outerHTTP.statusCode == 401 && !retriedClockSkew && GatewayRuntimeState.shared.epoch == reqEpoch,
               let errData = errPreview,
               let serverTs = E2EECrypto.parseClockSkewServerTimestamp(statusCode: 401, data: errData) {
                try? FileManager.default.removeItem(at: tempEncURL)
                E2EECrypto.shared.recordClockSkew(host: originalURL.host ?? "", serverTsMs: serverTs)
                return try await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress, retriedClockSkew: true)
            }
            let decorated = (decorateResponse(outerHTTP, url: originalURL, data: errPreview, trustedByE2EE: false, authenticatedRequest: false, fromOuterE2EELayer: true, requestEpoch: reqEpoch) as? HTTPURLResponse) ?? outerHTTP
            return (tempEncURL, decorated, outerHTTP.statusCode)
        }
        if GatewayRuntimeState.shared.epoch == reqEpoch {
            E2EECrypto.shared.observeServerCapabilities(from: outerHTTP, url: originalURL)
        }

        defer { try? FileManager.default.removeItem(at: tempEncURL) }
        try Task.checkCancellation()
        let encData = try Data(contentsOf: tempEncURL, options: .mappedIfSafe)
        let (innerData, innerResp) = try E2EECrypto.shared.unwrapHTTPResponse(
            encData: encData,
            originalURL: originalURL,
            deviceID: deviceID,
            key: key
        )
        try Task.checkCancellation()

        let plainTempURL = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        try innerData.write(to: plainTempURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        let decorated = (decorateResponse(innerResp, url: originalURL, trustedByE2EE: true, authenticatedRequest: true, requestEpoch: reqEpoch) as? HTTPURLResponse) ?? innerResp
        if (200...299).contains(decorated.statusCode), !innerData.isEmpty {
            let size = Int64(innerData.count)
            onProgress?(1.0, size, size)
        }
        return (plainTempURL, decorated, 200)
    }

    @concurrent
    func downloadOverE2EE(
        _ req: URLRequest,
        reqEpoch: UInt64,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?
    ) async throws -> (URL, HTTPURLResponse) {
        guard let originalURL = req.url else {
            throw URLError(.badURL)
        }
        var latest = try await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress)
        var transferredFile = false
        defer {
            if !transferredFile {
                try? FileManager.default.removeItem(at: latest.fileURL)
            }
        }
        guard latest.outerStatus != 200 else {
            transferredFile = true
            return (latest.fileURL, latest.response)
        }

        let errSnippet = Self.readBoundedFilePrefix(at: latest.fileURL, maxBytes: 4096) ?? Data()
        let classification = Self.isOuterRelayRetryableStatus(
            latest.outerStatus,
            headers: latest.response.allHeaderFields,
            data: errSnippet
        )
        // HTTP 524 already waited for Cloudflare's full origin timeout (~100s); surface immediately
        // so the user sees the timeout + retry UI instead of hanging through another full timeout window.
        guard classification.retryable, latest.outerStatus != 524, !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
            transferredFile = true
            return (latest.fileURL, latest.response)
        }

        if latest.outerStatus == 429 {
            relayBurstPacer.recordThrottle(host: originalURL.host ?? "")
            for attemptIndex in 0..<Self.maxTransientRateLimitRetries {
                let backoff = Self.transientRateLimitBackoffSeconds(
                    attempt: attemptIndex,
                    retryAfterHeader: latest.response.value(forHTTPHeaderField: "Retry-After")
                )
                try await Task.sleep(nanoseconds: UInt64(backoff * 1_000_000_000))
                guard !Task.isCancelled, GatewayRuntimeState.shared.epoch == reqEpoch else {
                    transferredFile = true
                    return (latest.fileURL, latest.response)
                }
                guard let attempt = try? await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress) else {
                    break
                }
                try? FileManager.default.removeItem(at: latest.fileURL)
                latest = attempt
                if latest.outerStatus == 200 {
                    transferredFile = true
                    return (latest.fileURL, latest.response)
                }
                if latest.outerStatus != 429 {
                    break
                }
                let nextSnippet = Self.readBoundedFilePrefix(at: latest.fileURL, maxBytes: 4096) ?? Data()
                let nextClass = Self.isOuterRelayRetryableStatus(
                    latest.outerStatus,
                    headers: latest.response.allHeaderFields,
                    data: nextSnippet
                )
                guard nextClass.retryable else {
                    break
                }
                relayBurstPacer.recordThrottle(host: originalURL.host ?? "")
            }
        } else if latest.outerStatus != 503 && latest.outerStatus != 530 {
            try await Task.sleep(nanoseconds: 250_000_000)
            guard GatewayRuntimeState.shared.epoch == reqEpoch else {
                transferredFile = true
                return (latest.fileURL, latest.response)
            }
            if let attempt = try? await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress) {
                try? FileManager.default.removeItem(at: latest.fileURL)
                latest = attempt
                if latest.outerStatus == 200 {
                    transferredFile = true
                    return (latest.fileURL, latest.response)
                }
            }
        }

        if (latest.outerStatus == 503 || latest.outerStatus == 502 || latest.outerStatus == 530) && GatewayRuntimeState.shared.epoch == reqEpoch {
            if let migratedBase = await RelayPoolResolver.shared.migrateRelayHostIfNeeded(failedURL: originalURL, expectedEpoch: reqEpoch),
               GatewayRuntimeState.shared.epoch == reqEpoch,
               let migratedReq = Self.rewrittenRequest(req, toBaseURL: migratedBase),
               let migrated = try? await downloadOverE2EEOnce(migratedReq, reqEpoch: reqEpoch, onProgress: onProgress) {
                try? FileManager.default.removeItem(at: latest.fileURL)
                latest = migrated
            } else if latest.outerStatus == 503 && GatewayRuntimeState.shared.epoch == reqEpoch {
                try await Task.sleep(nanoseconds: 800_000_000)
                if GatewayRuntimeState.shared.epoch == reqEpoch,
                   let healed = try? await downloadOverE2EEOnce(req, reqEpoch: reqEpoch, onProgress: onProgress) {
                    try? FileManager.default.removeItem(at: latest.fileURL)
                    latest = healed
                }
            }
        }

        transferredFile = true
        return (latest.fileURL, latest.response)
    }

    func downloadViaURLSession(
        _ request: URLRequest,
        onProgress: (@Sendable (Double, Int64, Int64) -> Void)?
    ) async throws -> (URL, HTTPURLResponse) {
        try Task.checkCancellation()
        var effectiveRequest = request
        if effectiveRequest.timeoutInterval <= 0 {
            effectiveRequest.timeoutInterval = 60
        }
        let handler = FileDownloadTaskHandler(onProgress: onProgress)
        let hub = sharedDownloadSession

        let taskHolder = OSAllocatedUnfairLock<URLSessionDownloadTask?>(initialState: nil)
        let cancelledFlag = OSAllocatedUnfairLock(initialState: false)
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<(URL, HTTPURLResponse), Error>) in
                handler.setContinuation(continuation)
                if cancelledFlag.withLock({ $0 }) {
                    handler.cancel()
                    return
                }
                let task = hub.makeDownloadTask(with: effectiveRequest, handler: handler)
                taskHolder.withLock { $0 = task }
                if cancelledFlag.withLock({ $0 }) {
                    hub.unregister(taskIdentifier: task.taskIdentifier)
                    task.cancel()
                    handler.cancel()
                    return
                }
                task.resume()
            }
        } onCancel: {
            cancelledFlag.withLock { $0 = true }
            if let task = taskHolder.withLock({ $0 }) {
                hub.unregister(taskIdentifier: task.taskIdentifier)
                task.cancel()
            }
            handler.cancel()
        }
    }
    
    /// ATS blocks cleartext HTTP to Tailscale private hosts (NSAllowsLocalNetworking only exempts RFC1918/loopback/.local),
    /// and may also block RFC1918 cleartext over URLSession when routed through cellular PacketTunnel VPNs (e.g. Tailscale
    /// Subnet Router) or explicitly probed LAN routes on cellular.
    /// Only Tailscale virtual hosts and non-Wi-Fi RFC1918 hosts use NWConnection cleartext transport; public cleartext is rejected above.
    nonisolated public static func requiresCleartextATSBypass(_ url: URL?) -> Bool {
        guard let url, url.scheme?.lowercased() == "http" else { return false }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if isTailscaleHost(host) {
            return true
        }
        return !NetworkStatus.shared.isWifi && isLanOnlyHost(host)
    }

    /// ATS also blocks cleartext `ws://` WebSocket connections over `URLSession` to Tailscale private hosts
    /// and potentially RFC1918 subnet-routed hosts on cellular.
    nonisolated public static func requiresCleartextWebSocketATSBypass(_ url: URL?) -> Bool {
        guard let url, let scheme = url.scheme?.lowercased(), scheme == "ws" || scheme == "http" else { return false }
        let host = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        if isTailscaleHost(host) {
            return true
        }
        return !NetworkStatus.shared.isWifi && isLanOnlyHost(host)
    }

    /// Fetches data with `URLCache.shared` support while routing Tailscale cleartext HTTP and
    /// Cloudflare Anycast HTTPS through `NetworkTransport` so image/media loaders never fail ATS.
    @concurrent
    public func fetchCachedData(for request: URLRequest) async throws -> (Data, URLResponse) {
        if request.cachePolicy == .returnCacheDataElseLoad || request.cachePolicy == .returnCacheDataDontLoad {
            if let cached = URLCache.shared.cachedResponse(for: request) {
                return (cached.data, cached.response)
            }
            if request.cachePolicy == .returnCacheDataDontLoad {
                throw URLError(.resourceUnavailable)
            }
        }
        let bypassedURLSession = Self.requiresCleartextATSBypass(request.url) ||
            (request.url?.scheme?.lowercased() == "https" &&
             CloudflareAnycastAccelerator.isCloudflareTunnelHost(request.url?.host ?? "") &&
             CloudflareAnycastAccelerator.verifiedPrimaryIP != nil)
        let (data, response) = try await send(request: request)
        if bypassedURLSession,
           request.cachePolicy != .reloadIgnoringLocalCacheData,
           let http = response as? HTTPURLResponse,
           (200..<300).contains(http.statusCode) {
            URLCache.shared.storeCachedResponse(CachedURLResponse(response: response, data: data), for: request)
        }
        return (data, response)
    }
    
    // MARK: - Accelerated Connection Pool
    
    internal actor AcceleratedConnectionPool {
        static let shared = AcceleratedConnectionPool()
        
        struct Entry {
            let connection: NWConnection
            let host: String
            let lastUsed: Date
        }
        
        /// Idle keep-alive connections per "\(scheme):\(ip):\(port)", most recently used last. HTTP/1.1
        /// carries one request at a time per connection, so concurrent requests (list, quotas, status and
        /// messages on launch) each need their own; keeping several avoids a fresh TCP(+TLS) handshake.
        private var pool: [String: [Entry]] = [:]
        private static let maxIdlePerKey = 4
        private static let idleTimeout: TimeInterval = 15.0

        func acquire(
            ip: String,
            host: String,
            port: NWEndpoint.Port,
            parameters: NWParameters,
            scheme: String = "https"
        ) -> (NWConnection, Bool) {
            let key = "\(scheme):\(ip):\(port.rawValue)"
            var idle = pool[key] ?? []
            var reusable: NWConnection?
            while reusable == nil, let entry = idle.popLast() {
                if entry.connection.state == .ready &&
                   entry.host == host &&
                   Date().timeIntervalSince(entry.lastUsed) < Self.idleTimeout {
                    reusable = entry.connection
                } else {
                    entry.connection.cancel()
                }
            }
            pool[key] = idle.isEmpty ? nil : idle
            if let reusable {
                return (reusable, true)
            }
            let conn = NWConnection(host: NWEndpoint.Host(ip), port: port, using: parameters)
            return (conn, false)
        }

        func release(
            connection: NWConnection,
            ip: String,
            host: String,
            port: NWEndpoint.Port,
            canReuse: Bool,
            scheme: String = "https"
        ) {
            let key = "\(scheme):\(ip):\(port.rawValue)"
            guard canReuse && connection.state == .ready else {
                connection.cancel()
                return
            }
            var idle = pool[key] ?? []
            idle.append(Entry(connection: connection, host: host, lastUsed: Date()))
            while idle.count > Self.maxIdlePerKey {
                idle.removeFirst().connection.cancel()
            }
            pool[key] = idle
        }

        func evict(ip: String, scheme: String? = nil) {
            for key in Array(pool.keys) {
                let matches: Bool
                if let scheme {
                    matches = key.hasPrefix("\(scheme):\(ip):")
                } else {
                    matches = key.contains(":\(ip):")
                }
                if matches, let entries = pool.removeValue(forKey: key) {
                    for entry in entries {
                        entry.connection.cancel()
                    }
                }
            }
        }

        func evictAll() {
            for (_, entries) in pool {
                for entry in entries {
                    entry.connection.cancel()
                }
            }
            pool.removeAll()
        }
    }
    
    func sendCloudflareAcceleratedHTTPS(_ request: URLRequest, anycastIP: String) async throws -> (Data, URLResponse) {
        guard let url = request.url else {
            throw URLError(.badURL)
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty else {
            throw URLError(.badURL)
        }
        
        let tlsOptions = NWProtocolTLS.Options()
        sec_protocol_options_set_tls_server_name(tlsOptions.securityProtocolOptions, bareHost)
        let parameters = NWParameters(tls: tlsOptions)
        
        guard let portNum = UInt16(exactly: url.port ?? 443),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.badURL)
        }
        
        for attempt in 0..<2 {
            let (connection, isReused) = await AcceleratedConnectionPool.shared.acquire(
                ip: anycastIP, host: bareHost, port: port, parameters: parameters
            )
            
            if !isReused {
                do {
                    try await Self.waitUntilReady(connection, timeout: request.timeoutInterval > 0 ? min(request.timeoutInterval, 5) : 5)
                } catch {
                    connection.cancel()
                    throw error
                }
            }
            
            let isHead = (request.httpMethod?.uppercased() == "HEAD")
            let payload = HTTP11Codec.buildRequest(request, url: url, bareHost: bareHost, keepAlive: !isHead)
            var canReuse = false
            var requestDispatched = false
            do {
                try await Self.sendAll(connection, payload)
                requestDispatched = true
                let (raw, mustClose) = try await Self.receiveHTTPMessage(
                    connection,
                    timeout: request.timeoutInterval > 0 ? max(request.timeoutInterval, 30) : 30,
                    expectNoBody: isHead
                )
                let (data, response) = try HTTP11Codec.parseResponse(raw, url: url, expectNoBody: isHead)
                
                if isHead || mustClose {
                    canReuse = false
                } else if let http = response as? HTTPURLResponse,
                   let connHeader = http.value(forHTTPHeaderField: "Connection"),
                   connHeader.lowercased().contains("close") {
                    canReuse = false
                } else {
                    canReuse = true
                }
                
                await AcceleratedConnectionPool.shared.release(
                    connection: connection, ip: anycastIP, host: bareHost, port: port, canReuse: canReuse
                )
                return (data, response)
            } catch {
                connection.cancel()
                let isTimedOut = (error as? URLError)?.code == .timedOut
                let isCancelled = (error is CancellationError) || (error as? URLError)?.code == .cancelled
                if isCancelled {
                    throw error
                }
                if requestDispatched {
                    throw AnycastDispatchError.failedAfterDispatch(error)
                }
                if isReused && attempt == 0 && !isTimedOut {
                    continue
                }
                throw error
            }
        }
        
        throw URLError(.cannotConnectToHost)
    }

    /// Streams a file upload over cleartext HTTP via `NWConnection` (for Tailscale ATS bypass),
    /// reporting chunk-level upload progress (0...0.95) without buffering the entire file in memory.
    @concurrent
    public func uploadCleartextHTTP(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        guard let url = req.url else {
            throw URLError(.badURL)
        }
        guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
            throw CancellationError()
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty,
              Self.isLocalOrPrivateHost(bareHost),
              let portNum = UInt16(exactly: url.port ?? 80),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.appTransportSecurityRequiresSecureConnection)
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           Self.isConfiguredGatewayOrigin(url),
           !Self.isUnauthenticatedProbePath(url.path),
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let connection = NWConnection(host: NWEndpoint.Host(bareHost), port: port, using: .tcp)
        try await Self.waitUntilReady(connection, timeout: req.timeoutInterval > 0 ? min(req.timeoutInterval, 15) : 15)
        defer { connection.cancel() }

        let (data, response) = try await Self.streamFileUpload(
            connection: connection,
            request: req,
            url: url,
            bareHost: bareHost,
            fileURL: fileURL,
            onProgress: onProgress
        )
        return (data, decorateResponse(response, url: req.url, forcedCellular: isCellular, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    /// Streams a file upload over HTTPS via Cloudflare Anycast acceleration (`NWConnection` + TLS + SNI),
    /// reporting 32 KB chunk-level upload progress (0...0.95) without URLSession's 1–2 MB chunk buffering.
    @concurrent
    public func uploadCloudflareAcceleratedHTTPS(
        request: URLRequest,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)? = nil
    ) async throws -> (Data, URLResponse) {
        let reqEpoch = GatewayRuntimeState.shared.epoch
        var req = request
        guard let url = req.url, url.scheme?.lowercased() == "https" else {
            throw URLError(.badURL)
        }
        guard !GatewayRuntimeState.shared.isOriginOwnedByInactiveProfile(url) else {
            throw CancellationError()
        }
        let bareHost = (url.host ?? "").trimmingCharacters(in: CharacterSet(charactersIn: "[]"))
        guard !bareHost.isEmpty else {
            throw URLError(.badURL)
        }
        if let token = KeychainHelper.shared.read(key: .deviceToken), !token.isEmpty,
           Self.isConfiguredGatewayOrigin(url),
           !Self.isUnauthenticatedProbePath(url.path),
           req.value(forHTTPHeaderField: "Authorization") == nil {
            req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        let tlsOptions = NWProtocolTLS.Options()
        sec_protocol_options_set_tls_server_name(tlsOptions.securityProtocolOptions, bareHost)
        let parameters = NWParameters(tls: tlsOptions)

        guard let anycastIP = CloudflareAnycastAccelerator.verifiedPrimaryIP else {
            throw URLError(.cannotFindHost)
        }
        guard let portNum = UInt16(exactly: url.port ?? 443),
              let port = NWEndpoint.Port(rawValue: portNum) else {
            throw URLError(.badURL)
        }

        let connection = NWConnection(host: NWEndpoint.Host(anycastIP), port: port, using: parameters)
        try await Self.waitUntilReady(connection, timeout: req.timeoutInterval > 0 ? min(req.timeoutInterval, 10) : 10)
        defer { connection.cancel() }

        let (data, response) = try await Self.streamFileUpload(
            connection: connection,
            request: req,
            url: url,
            bareHost: bareHost,
            fileURL: fileURL,
            onProgress: onProgress
        )
        if let http = response as? HTTPURLResponse,
           http.statusCode == 403,
           CloudflareAnycastAccelerator.isError1034Body(data) {
            CloudflareAnycastAccelerator.shared.reportEdgeRestricted(ip: anycastIP)
            throw URLError(.cannotConnectToHost)
        }
        return (data, decorateResponse(response, url: req.url, authenticatedRequest: Self.hasAuthCredentials(req), requestEpoch: reqEpoch))
    }

    @concurrent
    static func streamFileUpload(
        connection: NWConnection,
        request: URLRequest,
        url: URL,
        bareHost: String,
        fileURL: URL,
        onProgress: (@Sendable (Double) -> Void)?
    ) async throws -> (Data, URLResponse) {
        let handle = try FileHandle(forReadingFrom: fileURL)
        defer { try? handle.close() }
        let totalBytes = Int64(try handle.seekToEnd())
        try handle.seek(toOffset: 0)

        let head = HTTP11Codec.buildRequestHead(request, url: url, bareHost: bareHost, keepAlive: false, contentLength: totalBytes)
        try await sendAll(connection, head)

        let chunkSize = 32 * 1024
        var totalSent: Int64 = 0
        var lastPercent = -1
        while true {
            try Task.checkCancellation()
            guard let chunk = try handle.read(upToCount: chunkSize), !chunk.isEmpty else {
                break
            }
            try await sendAll(connection, chunk)
            totalSent += Int64(chunk.count)
            if totalBytes > 0 {
                // Cap streaming progress at 0.95 until the gateway finishes persisting and returns 200 OK.
                let rawProgress = max(0, min(1, Double(totalSent) / Double(totalBytes)))
                let scaled = min(0.95, rawProgress * 0.95)
                let percent = Int((scaled * 100).rounded(.down))
                if percent > lastPercent {
                    lastPercent = percent
                    onProgress?(scaled)
                }
            }
        }

        let (raw, _) = try await receiveHTTPMessage(connection, timeout: request.timeoutInterval > 0 ? max(request.timeoutInterval, 60) : 60)
        return try HTTP11Codec.parseResponse(raw, url: url)
    }
}
