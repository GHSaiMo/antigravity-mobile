import Foundation
import os

private nonisolated struct CachedMessagesETagEntry: Sendable {
    let etag: String
    let result: FetchMessagesResult
}

private nonisolated let cascadeMessagesETagCache = OSAllocatedUnfairLock(initialState: [String: CachedMessagesETagEntry]())

extension APIClient {
    public func invalidateMessagesETagCache(for cascadeId: String) {
        guard !cascadeId.isEmpty else { return }
        let token = "cascadeId=\(cascadeId)"
        cascadeMessagesETagCache.withLock { store in
            store = store.filter { !$0.key.contains(token) }
        }
    }

    internal nonisolated func decodeFetchMessagesResult(from data: Data, baseURL: URL, cascadeId: String? = nil) throws -> FetchMessagesResult {
        let decoded = try JSONDecoder().decode(PaginatedMessagesResponse.self, from: data)
        let chatMessages = (decoded.messages ?? []).map { item -> ChatMessage in
            let sender = ChatMessage.MessageSender.resolve(
                type: item.type,
                text: item.text,
                artifacts: item.artifacts,
                toolCount: item.toolCount,
                toolNames: item.toolNames,
                toolDetails: item.toolDetails
            )

            let imgDataList = (item.media ?? []).compactMap { Data(base64Encoded: $0) }

            let resolvedImageUrls: [String] = {
                let rawList = item.imageUrls ?? []
                return rawList
                    .filter { FileIconResolver.isImage(for: $0) }
                    .map { self.resolveMediaURL($0, baseURL: baseURL, cascadeId: cascadeId) }
            }()

            return ChatMessage(
                id: item.id,
                sender: sender,
                content: item.text,
                thinking: item.thinking,
                toolCount: item.toolCount ?? 0,
                toolNames: item.toolNames ?? [],
                imageDataList: imgDataList,
                imageUrls: resolvedImageUrls,
                artifacts: item.artifacts ?? [],
                stepIndex: item.stepIndex,
                attemptCount: item.attemptCount,
                maxAttempts: item.maxAttempts,
                model: item.model,
                modelName: item.modelName,
                subagent: item.subagent,
                workflow: item.workflow,
                stepPlan: item.stepPlan,
                answeredQuestion: item.answeredQuestion,
                focusText: item.focusText,
                startedAt: item.startedAt,
                timestamp: item.timestamp,
                durationMs: item.durationMs,
                slashCommands: item.slashCommands,
                quotes: item.quotes,
                clientMessageId: item.clientMessageId,
                errorKind: item.errorKind,
                isOverflow: item.isOverflow,
                thinkingDuration: item.thinkingDuration,
                thinkingBlocks: item.thinkingBlocks,
                toolDetails: item.toolDetails,
                isScheduledTask: item.isScheduledTask,
                voiceChat: item.voiceChat
            )
        }

        let lastUserIdx = chatMessages.lastIndex(where: { $0.isUser }) ?? -1
        let latestTurnMessages = lastUserIdx >= 0 ? chatMessages.suffix(from: lastUserIdx + 1) : chatMessages[...]
        let latestTurnHasErr = latestTurnMessages.contains(where: { $0.isError }) && !(latestTurnMessages.last?.isAgent == true)
        let isErr = decoded.hasError ?? (decoded.status == "CASCADE_RUN_STATUS_ERROR" || latestTurnHasErr)
        let errMsg = decoded.errorMessage ?? latestTurnMessages.last(where: { $0.isError })?.content

        let sanitizedQueuedMessages: [QueuedMessageItem] = (decoded.queuedMessages ?? []).map { qm in
            let resolvedURLs: [String]? = qm.imageUrls.map { list in
                list
                    .filter { FileIconResolver.isImage(for: $0) }
                    .map { self.resolveMediaURL($0, baseURL: baseURL, cascadeId: cascadeId) }
            }
            return QueuedMessageItem(
                id: qm.id,
                text: qm.text,
                createdAt: qm.createdAt,
                media: qm.media,
                imageUrls: (resolvedURLs?.isEmpty == false) ? resolvedURLs : nil,
                clientMessageId: qm.clientMessageId
            )
        }

        return FetchMessagesResult(
            status: isErr ? "CASCADE_RUN_STATUS_ERROR" : decoded.status,
            messages: chatMessages,
            totalSteps: decoded.totalSteps,
            totalTools: decoded.totalTools,
            totalMessages: decoded.totalMessages,
            duration: decoded.duration,
            hasMore: decoded.hasMore,
            nextOffset: decoded.nextOffset,
            historyEpoch: decoded.historyEpoch,
            incremental: decoded.incremental ?? false,
            deltaFromOffset: decoded.deltaFromOffset ?? 0,
            truncated: decoded.truncated ?? false,
            turnOutline: decoded.turnOutline,
            cascadeConfigRaw: decoded.cascadeConfigRaw,
            title: decoded.title,
            canProceed: decoded.canProceed ?? false,
            proceedDismissed: decoded.proceedDismissed ?? false,
            errorDismissed: decoded.errorDismissed ?? false,
            interactionDismissed: decoded.interactionDismissed ?? false,
            attentionRev: decoded.attentionRev ?? 0,
            proceedArtifactUri: decoded.proceedArtifactUri,
            pendingInteraction: decoded.pendingInteraction,
            queuedMessages: sanitizedQueuedMessages,
            scheduledMessages: decoded.scheduledMessages ?? [],
            queueMode: decoded.queueMode,
            managedQueueEnabled: decoded.managedQueueEnabled,
            deliveryStrategy: decoded.deliveryStrategy,
            runningTasks: decoded.runningTasks ?? [],
            activeModel: decoded.activeModel,
            activeModelName: decoded.activeModelName,
            modelDisplayName: decoded.modelDisplayName,
            desktopActiveModel: decoded.desktopActiveModel,
            desktopActiveModelName: decoded.desktopActiveModelName,
            startedAt: decoded.startedAt,
            hasError: isErr,
            errorMessage: errMsg,
            swarm: decoded.swarm,
            contextMeter: decoded.contextMeter,
            subagents: decoded.subagents,
            parentConversationId: decoded.parentConversationId,
            subagentRole: decoded.subagentRole,
            subagentModel: decoded.subagentModel,
            suggestedResponses: decoded.suggestedResponses,
            suggestedResponseSource: decoded.suggestedResponseSource,
            activeFocus: decoded.activeFocus,
            activeFocusStartedAt: decoded.activeFocusStartedAt,
            activePlan: decoded.activePlan,
            branchOrigin: decoded.branchOrigin,
            sideQuestions: decoded.sideQuestions,
            isScheduledTask: decoded.isScheduledTask,
            ciRuns: decoded.ciRuns
        )
    }

    // Fast lightweight paginated / incremental messages endpoint served by Go gateway
    @concurrent
    public func fetchMessages(
        cascadeId: String,
        limit: Int = 10,
        offset: Int? = nil,
        fromOffset: Int? = nil,
        afterOffset: Int? = nil,
        knownEpoch: String? = nil,
        lastMessageId: String? = nil,
        baseURL: URL
    ) async throws -> FetchMessagesResult {
        var comps = URLComponents(url: baseURL.appendingPathComponent("gateway/cascade/messages"), resolvingAgainstBaseURL: true)
        var queryItems = [
            URLQueryItem(name: "cascadeId", value: cascadeId),
            URLQueryItem(name: "limit", value: "\(limit)")
        ]
        if let o = offset {
            queryItems.append(URLQueryItem(name: "offset", value: "\(o)"))
        }
        if let fo = fromOffset {
            queryItems.append(URLQueryItem(name: "fromOffset", value: "\(fo)"))
        }
        if let ao = afterOffset {
            queryItems.append(URLQueryItem(name: "afterOffset", value: "\(ao)"))
        }
        if let ke = knownEpoch, !ke.isEmpty {
            queryItems.append(URLQueryItem(name: "knownEpoch", value: ke))
        }
        if let lmid = lastMessageId, !lmid.isEmpty {
            queryItems.append(URLQueryItem(name: "lastMessageId", value: lmid))
        }
        comps?.queryItems = queryItems
        
        guard let url = comps?.url else { throw APIError.invalidURL }
        let cacheKey = url.absoluteString
        let cachedEntry = cascadeMessagesETagCache.withLock { $0[cacheKey] }
        
        var request = URLRequest(url: url)
        request.timeoutInterval = 15
        request.cachePolicy = .reloadIgnoringLocalCacheData
        if let etag = cachedEntry?.etag, !etag.isEmpty {
            request.setValue(etag, forHTTPHeaderField: "If-None-Match")
        }
        
        do {
            let (data, response) = try await transport.send(request: request)
            if let httpResp = response as? HTTPURLResponse {
                if httpResp.statusCode == 304, let cached = cachedEntry {
                    return cached.result
                }
                if httpResp.statusCode == 200 {
                    let result = try decodeFetchMessagesResult(from: data, baseURL: baseURL, cascadeId: cascadeId)
                    if let respETag = httpResp.value(forHTTPHeaderField: "ETag")?.trimmingCharacters(in: .whitespacesAndNewlines), !respETag.isEmpty {
                        cascadeMessagesETagCache.withLock { store in
                            if store.count >= 32 && store[cacheKey] == nil {
                                store.removeAll(keepingCapacity: true)
                            }
                            store[cacheKey] = CachedMessagesETagEntry(etag: respETag, result: result)
                        }
                    }
                    return result
                }
                if httpResp.statusCode == 404 || httpResp.statusCode == 501 {
                    // Truly legacy gateway without /gateway/cascade/messages: allow fallback below
                } else {
                    if let upstreamErr = APIError.upstreamUnavailableIfMatched(
                        statusCode: httpResp.statusCode,
                        headers: httpResp.allHeaderFields,
                        data: data
                    ) {
                        throw upstreamErr
                    }
                    throw APIError.serverError(statusCode: httpResp.statusCode, message: "HTTP \(httpResp.statusCode)")
                }
            }
        } catch let apiErr as APIError {
            throw apiErr
        } catch {
            // Do NOT silently fall back to heavy full-history GetCascadeTrajectory RPC on timeouts/network drops.
            throw error
        }
        
        let (status, msgs, steps, tools, dur, title, hasErr, errMsg) = try await fetchTrajectory(cascadeId: cascadeId, baseURL: baseURL)
        return FetchMessagesResult(
            status: status,
            messages: msgs,
            totalSteps: steps,
            totalTools: tools,
            totalMessages: msgs.count,
            duration: dur,
            hasMore: false,
            nextOffset: 0,
            historyEpoch: nil,
            incremental: false,
            deltaFromOffset: 0,
            truncated: false,
            turnOutline: nil,
            cascadeConfigRaw: nil,
            title: title,
            canProceed: false,
            proceedDismissed: false,
            errorDismissed: false,
            interactionDismissed: false,
            attentionRev: 0,
            proceedArtifactUri: nil,
            pendingInteraction: nil,
            queuedMessages: [],
            queueMode: nil,
            managedQueueEnabled: nil,
            deliveryStrategy: nil,
            runningTasks: [],
            activeModel: nil,
            activeModelName: nil,
            modelDisplayName: nil,
            desktopActiveModel: nil,
            desktopActiveModelName: nil,
            startedAt: nil,
            hasError: hasErr,
            errorMessage: errMsg,
            swarm: nil,
            contextMeter: nil,
            subagents: nil,
            parentConversationId: nil,
            subagentRole: nil,
            subagentModel: nil,
            suggestedResponses: nil,
            suggestedResponseSource: nil,
            activeFocus: nil,
            activeFocusStartedAt: nil,
            activePlan: nil,
            branchOrigin: nil,
            sideQuestions: nil,
            isScheduledTask: nil
        )
    }
    
    // Fetch trajectory steps and parse into streamlined ChatMessage array
    public func fetchTrajectory(cascadeId: String, baseURL: URL) async throws -> (status: String, messages: [ChatMessage], totalSteps: Int, totalTools: Int, duration: String, title: String?, hasError: Bool, errorMessage: String?) {
        let req = GetCascadeTrajectoryRequest(cascadeId: cascadeId)
        let resp: GetCascadeTrajectoryResponse = try await rpc(
            method: "GetCascadeTrajectory",
            body: req,
            baseURL: baseURL
        )
        
        guard let traj = resp.trajectory, let steps = traj.steps else {
            return ("UNKNOWN", [], 0, 0, String(localized: "0秒"), nil, false, nil)
        }
        
        var messages: [ChatMessage] = []
        var pendingTools: [String] = []
        var totalToolsCount = 0
        
        func flushTools() {
            guard !pendingTools.isEmpty else { return }
            let count = pendingTools.count
            totalToolsCount += count
            let allTools = pendingTools
            let toolId = "tools-\(messages.count)"
            messages.append(ChatMessage(
                id: toolId,
                sender: .toolBatch(count: count, tools: allTools),
                content: String(localized: "已执行 \(count) 次工具调用", locale: AppUILanguage.westernDigitLocale),
                toolCount: count,
                toolNames: allTools
            ))
            pendingTools.removeAll()
        }
        
        for (idx, step) in steps.enumerated() {
            let type = step.type ?? ""
            
            if type == "CORTEX_STEP_TYPE_USER_INPUT" {
                flushTools()
                let extracted = step.userInput?.extractTextAndSlashCommands() ?? (text: "", slashCommands: [])
                let text = extracted.text
                let slashCommands = extracted.slashCommands
                let quotes = step.userInput?.extractQuotes() ?? []
                let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
                let isSystemApproval = trimmed.hasPrefix("Comments on artifact URI:") || trimmed.contains("The user has approved this document")
                
                var images: [Data] = []
                var imageUrls: [String] = []
                var nonImageMediaFiles: [String] = []
                if let mediaList = step.userInput?.media {
                    for media in mediaList {
                        if let u = media.uri, !u.isEmpty {
                            if FileIconResolver.isImage(for: u) {
                                imageUrls.append(resolveMediaURL(u, baseURL: baseURL, cascadeId: cascadeId))
                            } else {
                                nonImageMediaFiles.append(u)
                            }
                        }
                        if let thumb = media.thumbnail, !thumb.isEmpty, let data = Data(base64Encoded: thumb) {
                            images.append(data)
                        } else if let inline = media.inlineData, !inline.isEmpty, let data = Data(base64Encoded: inline) {
                            if media.mimeType?.lowercased().hasPrefix("image/") != false {
                                images.append(data)
                            }
                        }
                    }
                }
                if let imgList = step.userInput?.images {
                    for img in imgList {
                        if let b64 = img.base64Data, !b64.isEmpty, let data = Data(base64Encoded: b64) {
                            images.append(data)
                        }
                    }
                }
                
                var effectiveText = text
                if !nonImageMediaFiles.isEmpty && !AttachmentRules.hasAttachmentBlock(in: effectiveText) {
                    var lines: [String] = [AttachmentRules.localizedBlockHeader]
                    for rawURI in nonImageMediaFiles {
                        let path = rawURI.hasPrefix("file://") ? String(rawURI.dropFirst(7)) : rawURI
                        let ext = (path as NSString).pathExtension.lowercased()
                        let sizeStr: String = {
                            if let attr = try? FileManager.default.attributesOfItem(atPath: path), let s = attr[.size] as? Int64, s > 0 {
                                return formatFileSize(s)
                            }
                            return String(localized: "已上传")
                        }()
                        lines.append("- \(path) (\(ext), \(sizeStr))")
                    }
                    if effectiveText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        effectiveText = lines.joined(separator: "\n")
                    } else {
                        var base = effectiveText
                        while base.hasSuffix("\n") { base.removeLast() }
                        effectiveText = base + "\n\n" + lines.joined(separator: "\n")
                    }
                }
                
                for u in extractImageURLs(from: effectiveText) {
                    let resolved = resolveMediaURL(u, baseURL: baseURL, cascadeId: cascadeId)
                    if !imageUrls.contains(resolved) {
                        imageUrls.append(resolved)
                    }
                }
                
                if (!trimmed.isEmpty && !isSystemApproval) || !images.isEmpty || !imageUrls.isEmpty || !nonImageMediaFiles.isEmpty || !quotes.isEmpty {
                    messages.append(ChatMessage(
                        id: "step-\(idx)",
                        sender: .user,
                        content: effectiveText,
                        imageDataList: images,
                        imageUrls: imageUrls,
                        stepIndex: idx,
                        slashCommands: slashCommands.isEmpty ? nil : slashCommands,
                        quotes: quotes.isEmpty ? nil : quotes
                    ))
                }
            } else if type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
                let rawResponse = step.plannerResponse?.response?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let response = Self.cleanInternalSystemMessage(rawResponse)
                let thinking = step.plannerResponse?.thinking?.trimmingCharacters(in: .whitespacesAndNewlines)
                
                if !response.isEmpty {
                    flushTools()
                    
                    let extracted = extractImageURLs(from: response)
                    let resolved = extracted.map { resolveMediaURL($0, baseURL: baseURL, cascadeId: cascadeId) }
                    
                    messages.append(ChatMessage(
                        id: "step-\(idx)",
                        sender: .agent,
                        content: response,
                        thinking: thinking?.isEmpty == false ? thinking : nil,
                        imageUrls: resolved,
                        stepIndex: idx
                    ))
                }
            } else if type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
                let isUserVisible: Bool = {
                    if let em = step.errorMessage {
                        if em.shouldShowUser == true { return true }
                        if em.shouldShowModel == true { return false }
                        let short = (em.shortError ?? "").lowercased()
                        let userMsg = (em.userErrorMessage ?? "").lowercased()
                        if short.contains("stream was interrupted") || userMsg.contains("stream was interrupted") ||
                            short.contains("model produced invalid output") || userMsg.contains("model produced invalid output") {
                            return false
                        }
                        return true
                    }
                    if let err = step.error {
                        let short = (err.message ?? err.detail ?? "").lowercased()
                        if short.contains("stream was interrupted") || short.contains("model produced invalid output") {
                            return false
                        }
                        return true
                    }
                    return false
                }()
                if !isUserVisible {
                    continue
                }
                flushTools()
                let errText = step.errorMessage?.userErrorMessage
                    ?? step.errorMessage?.shortError
                    ?? step.errorMessage?.message
                    ?? step.error?.message
                    ?? String(localized: "执行遇到错误")
                let trimmed = errText.trimmingCharacters(in: .whitespacesAndNewlines)
                
                let parsed = Self.parseAttemptError(trimmed)
                if let last = messages.last, last.isError {
                    let prevParsed = Self.parseAttemptError(last.content)
                    if parsed.isAttempt && prevParsed.isAttempt && Self.normalizeErrKey(prevParsed.baseError) == Self.normalizeErrKey(parsed.baseError) {
                        let newAttempt = max(parsed.attempt, (last.attemptCount ?? prevParsed.attempt) + 1)
                        let maxAttempts = parsed.maxAttempts > 0 ? parsed.maxAttempts : (last.maxAttempts ?? 9)
                        let retried = String(localized: "已重试 \(newAttempt) 次", locale: AppUILanguage.westernDigitLocale)
                        let formatted = "\(parsed.prefix) (attempt \(newAttempt)/\(maxAttempts) · \(retried)): \(parsed.baseError)"
                        messages[messages.count - 1] = ChatMessage(
                            id: last.id,
                            sender: .error,
                            content: formatted,
                            stepIndex: last.stepIndex,
                            attemptCount: newAttempt,
                            maxAttempts: maxAttempts
                        )
                        continue
                    } else if !parsed.isAttempt && !prevParsed.isAttempt && Self.normalizeErrKey(last.content) == Self.normalizeErrKey(trimmed) {
                        let count = (last.attemptCount ?? 1) + 1
                        let retried = String(localized: "已重试 \(count) 次", locale: AppUILanguage.westernDigitLocale)
                        let formatted = "\(trimmed) (\(retried))"
                        messages[messages.count - 1] = ChatMessage(
                            id: last.id,
                            sender: .error,
                            content: formatted,
                            stepIndex: last.stepIndex,
                            attemptCount: count,
                            maxAttempts: nil
                        )
                        continue
                    }
                }
                
                let formatted = parsed.isAttempt ? "\(parsed.prefix) (attempt \(parsed.attempt)/\(parsed.maxAttempts)): \(parsed.baseError)" : trimmed
                messages.append(ChatMessage(
                    id: "step-\(idx)",
                    sender: .error,
                    content: formatted,
                    stepIndex: idx,
                    attemptCount: parsed.isAttempt ? parsed.attempt : nil,
                    maxAttempts: parsed.isAttempt ? parsed.maxAttempts : nil
                ))
            } else if type.hasPrefix("CORTEX_STEP_TYPE_") && type != "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" {
                let toolName: String = {
                    if let name = step.metadata?.toolCall?.name, !name.isEmpty {
                        return name
                    }
                    if let name = step.toolCall?.name, !name.isEmpty {
                        return name
                    }
                    if let action = step.metadata?.toolAction, !action.isEmpty {
                        return action
                    }
                    return type
                        .replacingOccurrences(of: "CORTEX_STEP_TYPE_", with: "")
                        .lowercased()
                }()
                pendingTools.append(toolName)
            }
        }
        
        flushTools()
        
        // Determine whether the latest turn has an unrecovered error
        var lastUserInputIndex = -1
        for (i, step) in steps.enumerated().reversed() {
            if step.type == "CORTEX_STEP_TYPE_USER_INPUT" {
                lastUserInputIndex = i
                break
            }
        }
        
        var latestTurnHasError = traj.hasError ?? false
        var latestTurnErrorMessage = traj.errorMessage
        
        var foundErrorInTurn = false
        var lastErrInTurn: String?
        for i in (lastUserInputIndex + 1)..<steps.count {
            let step = steps[i]
            if step.type == "CORTEX_STEP_TYPE_ERROR_MESSAGE" {
                let isUserVisible: Bool = {
                    if let em = step.errorMessage {
                        if em.shouldShowUser == true { return true }
                        if em.shouldShowModel == true { return false }
                        let short = (em.shortError ?? "").lowercased()
                        let userMsg = (em.userErrorMessage ?? "").lowercased()
                        if short.contains("stream was interrupted") || userMsg.contains("stream was interrupted") ||
                            short.contains("model produced invalid output") || userMsg.contains("model produced invalid output") {
                            return false
                        }
                        return true
                    }
                    if let err = step.error {
                        let short = (err.message ?? err.detail ?? "").lowercased()
                        if short.contains("stream was interrupted") || short.contains("model produced invalid output") {
                            return false
                        }
                        return true
                    }
                    return false
                }()
                if isUserVisible {
                    foundErrorInTurn = true
                    let errText = step.errorMessage?.userErrorMessage
                        ?? step.errorMessage?.shortError
                        ?? step.errorMessage?.message
                        ?? step.error?.message
                        ?? String(localized: "执行遇到错误")
                    lastErrInTurn = errText.trimmingCharacters(in: .whitespacesAndNewlines)
                }
            } else if step.type == "CORTEX_STEP_TYPE_PLANNER_RESPONSE" {
                let resp = Self.cleanInternalSystemMessage(step.plannerResponse?.response?.trimmingCharacters(in: .whitespacesAndNewlines) ?? "")
                if !resp.isEmpty {
                    foundErrorInTurn = false
                    lastErrInTurn = nil
                }
            }
        }
        
        if foundErrorInTurn {
            latestTurnHasError = true
            if latestTurnErrorMessage == nil {
                latestTurnErrorMessage = lastErrInTurn
            }
        } else if traj.hasError != true {
            latestTurnHasError = false
            latestTurnErrorMessage = nil
        }
        
        // Calculate total duration
        var durationString = String(localized: "0秒")
        let firstCreated = steps.first(where: { $0.metadata?.createdAt != nil })?.metadata?.createdAt
        let lastCreated = steps.last(where: { $0.metadata?.createdAt != nil })?.metadata?.createdAt
        
        if let firstStr = firstCreated, let lastStr = lastCreated {
            let (startDate, endDate) = Self.parseTrajectoryISODatePair(firstStr, lastStr)
            
            if let start = startDate, let end = endDate {
                let diff = max(0, Int(end.timeIntervalSince(start)))
                let hours = diff / 3600
                let minutes = (diff % 3600) / 60
                let secs = diff % 60
                if hours > 0 {
                    durationString = String(localized: "\(hours)小时\(minutes)分", locale: AppUILanguage.westernDigitLocale)
                } else if minutes > 0 {
                    durationString = String(localized: "\(minutes)分\(secs)秒", locale: AppUILanguage.westernDigitLocale)
                } else {
                    durationString = String(localized: "\(secs)秒", locale: AppUILanguage.westernDigitLocale)
                }
            }
        }
        
        var runStatus = resp.status ?? "DONE"
        if latestTurnHasError || runStatus == "CASCADE_RUN_STATUS_ERROR" {
            latestTurnHasError = true
            runStatus = "CASCADE_RUN_STATUS_ERROR"
        }
        let title = traj.annotations?.title ?? traj.summary
        return (runStatus, messages, steps.count, totalToolsCount, durationString, title, latestTurnHasError, latestTurnErrorMessage)
    }
    
    private nonisolated struct TrajectoryISOFormatters: @unchecked Sendable {
        let withFraction: ISO8601DateFormatter
        let standard: ISO8601DateFormatter
        init() {
            let f = ISO8601DateFormatter()
            f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            self.withFraction = f
            self.standard = ISO8601DateFormatter()
        }
    }

    private nonisolated static let trajectoryISOFormattersLock = OSAllocatedUnfairLock(initialState: TrajectoryISOFormatters())
    private nonisolated static let attemptErrorRegex = try? NSRegularExpression(
        pattern: #"(?i)^(.*?)\s*\(attempt\s+(\d+)(?:\s*(?:of|/)\s*(\d+))?(?:\s*[·,]\s*[^)]*)?\)\s*[:：\-]?\s*(.*)$"#,
        options: .dotMatchesLineSeparators
    )
    private nonisolated static let systemMessagePreambleRegex = try? NSRegularExpression(
        pattern: "(?is)The following is a <SYSTEM_MESSAGE> not actually sent by the user.*?(?:<SYSTEM_MESSAGE>|\\z)",
        options: []
    )
    private nonisolated static let systemMessageBlockRegex = try? NSRegularExpression(
        pattern: "(?is)<SYSTEM_MESSAGE>.*?</SYSTEM_MESSAGE>",
        options: []
    )

    private nonisolated static func parseTrajectoryISODatePair(_ firstStr: String, _ lastStr: String) -> (Date?, Date?) {
        trajectoryISOFormattersLock.withLock { fmts in
            let s = fmts.withFraction.date(from: firstStr) ?? fmts.standard.date(from: firstStr)
            let e = fmts.withFraction.date(from: lastStr) ?? fmts.standard.date(from: lastStr)
            return (s, e)
        }
    }

    static func parseAttemptError(_ text: String) -> (isAttempt: Bool, prefix: String, attempt: Int, maxAttempts: Int, baseError: String) {
        guard let regex = attemptErrorRegex else {
            return (false, "API error", 0, 0, text)
        }
        let ns = text as NSString
        guard let m = regex.firstMatch(in: text, options: [], range: NSRange(location: 0, length: ns.length)) else {
            return (false, "API error", 0, 0, text)
        }
        var prefix = ns.substring(with: m.range(at: 1)).trimmingCharacters(in: .whitespacesAndNewlines)
        if prefix.isEmpty { prefix = "API error" }
        let attempt = Int(ns.substring(with: m.range(at: 2))) ?? 1
        var maxAttempts = 0
        if m.numberOfRanges > 3 && m.range(at: 3).location != NSNotFound {
            maxAttempts = Int(ns.substring(with: m.range(at: 3))) ?? 0
        }
        if maxAttempts == 0 {
            maxAttempts = attempt <= 9 ? 9 : attempt
        }
        let baseError = ns.substring(with: m.range(at: 4)).trimmingCharacters(in: .whitespacesAndNewlines)
        return (true, prefix, attempt, maxAttempts, baseError)
    }

    static func normalizeErrKey(_ text: String) -> String {
        var s = text.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        while s.hasSuffix(".") || s.hasSuffix(":") || s.hasSuffix(";") || s.hasSuffix(",") {
            s.removeLast()
        }
        return s.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    /// Strips internal system/task protocol wrappers (<SYSTEM_MESSAGE>...</SYSTEM_MESSAGE>) and returns clean user-visible text.
    public static func cleanInternalSystemMessage(_ text: String) -> String {
        var t = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty { return "" }
        
        // Remove "The following is a <SYSTEM_MESSAGE>..." preamble first
        if let regex = systemMessagePreambleRegex {
            let range = NSRange(t.startIndex..<t.endIndex, in: t)
            t = regex.stringByReplacingMatches(in: t, options: [], range: range, withTemplate: "")
        }
        
        // Remove <SYSTEM_MESSAGE>...</SYSTEM_MESSAGE> blocks
        if let regex = systemMessageBlockRegex {
            let range = NSRange(t.startIndex..<t.endIndex, in: t)
            t = regex.stringByReplacingMatches(in: t, options: [], range: range, withTemplate: "")
        }
        
        t = t.trimmingCharacters(in: .whitespacesAndNewlines)
        if t.isEmpty || t == "</SYSTEM_MESSAGE>" || t == "<SYSTEM_MESSAGE>" {
            return ""
        }
        if t.hasPrefix("<SYSTEM_MESSAGE>") || t.hasPrefix("The following is a <SYSTEM_MESSAGE>") {
            return ""
        }
        if t.hasPrefix("[Message]") && t.contains("priority=MESSAGE_PRIORITY_") {
            return ""
        }
        if t.hasPrefix("Task id \"") && t.contains("finished with result:") {
            return ""
        }
        return t
    }
}
