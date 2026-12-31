import CryptoKit
import Foundation
import Observation

extension AIAssistManager {
    static func looksLikeBareCodeToken(_ t: String) -> Bool {
        if t.contains(where: { $0.isWhitespace }) { return false }
        let lower = t.lowercased()
        if lower.hasPrefix("http://") || lower.hasPrefix("https://") || lower.hasPrefix("file://") {
            return true
        }
        if t.hasPrefix("/") || t.contains("/Users/") || t.contains("/home/") || t.contains("C:\\") {
            return true
        }
        let codePunct = CharacterSet(charactersIn: "_./\\:+-=()[]{}<>@#$%^&*~")
        if t.unicodeScalars.contains(where: { codePunct.contains($0) }) {
            return true
        }
        var hasLower = false
        var hasInternalUpper = false
        for (idx, ch) in t.enumerated() {
            if ch.isLowercase {
                hasLower = true
            } else if idx > 0 && ch.isUppercase {
                hasInternalUpper = true
            }
        }
        return hasLower && hasInternalUpper
    }

    static let nonProseStripPatterns: [NSRegularExpression] = [
        try? NSRegularExpression(pattern: #"`[^`\n]+`"#),
        try? NSRegularExpression(pattern: #"\[([^\]]+)\]\([^)\n]+\)"#),
        try? NSRegularExpression(pattern: #"(?:https?|file|agy|ws|wss)://[^\s)\]>"]+"#, options: [.caseInsensitive]),
        try? NSRegularExpression(pattern: #"(?:~|\.{1,2})?(?:/[\w.@+\-]+){2,}"#),
        try? NSRegularExpression(pattern: #"\b[\w.\-]+\.(?:go|swift|ts|tsx|js|jsx|mjs|cjs|py|rs|java|kt|c|cc|cpp|h|hpp|m|mm|json|jsonl|yaml|yml|toml|md|html|css|scss|sql|sh|zsh|pb|proto|plist|xcstrings|xcodeproj)\b"#, options: [.caseInsensitive]),
        try? NSRegularExpression(pattern: #"@[a-zA-Z0-9_\-]+"#),
        try? NSRegularExpression(pattern: #"\b(?:[a-z]+(?:[A-Z][a-z0-9]+)+|[A-Z][a-z0-9]+(?:[A-Z][a-z0-9]+)+|[a-zA-Z0-9]+_[a-zA-Z0-9_]+)\b"#)
    ].compactMap { $0 }

    static let englishGlueRegex = try? NSRegularExpression(
        pattern: #"\b(?:the|and|for|with|from|into|without|while|when|where|after|before|should|would|could|must|will|can|is|are|was|were|be|been|being|have|has|had|this|that|these|those|not|all|any|each|every|both|between|across|through|during|under|over|about|against|update|updating|fix|fixing|check|checking|run|running|read|reading|write|writing|search|searching|build|building|test|testing|verify|verifying|add|adding|remove|removing|refactor|refactoring|inspect|inspecting|wait|waiting)\b"#,
        options: [.caseInsensitive]
    )

    static func stripNonProseTokens(_ text: String) -> String {
        var s = text
        for (idx, re) in nonProseStripPatterns.enumerated() {
            let range = NSRange(s.startIndex..<s.endIndex, in: s)
            s = re.stringByReplacingMatches(in: s, range: range, withTemplate: idx == 1 ? "$1" : " ")
        }
        return s
    }

    static func hasEnglishGlueWords(_ text: String) -> Bool {
        guard let re = englishGlueRegex else { return false }
        let range = NSRange(text.startIndex..<text.endIndex, in: text)
        return re.firstMatch(in: text, range: range) != nil
    }

    /// Quick client-side check so already-localized Chinese/Japanese text or bare paths/JSON/code tokens never trigger requests.
    public static func needsStepDetailTranslation(_ raw: String) -> Bool {
        let dev = DeviceTitleTargetLanguage.current()
        guard !dev.isEnglish else { return false }
        let t = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !t.isEmpty else { return false }
        if (t.hasPrefix("{") && t.hasSuffix("}")) || (t.hasPrefix("[") && t.hasSuffix("]")) {
            return false
        }
        if looksLikeBareCodeToken(t) {
            return false
        }

        let proseOnly = stripNonProseTokens(t)
        var hanCount = 0
        var kanaCount = 0
        var hangulCount = 0
        var cyrillicCount = 0
        var thaiCount = 0
        var arabicCount = 0
        var hebrewCount = 0
        var latinCount = 0
        var otherForeignCount = 0
        for scalar in proseOnly.unicodeScalars {
            let v = scalar.value
            if (0x4E00...0x9FFF).contains(v) || (0x3400...0x4DBF).contains(v) {
                hanCount += 1
            } else if (0x3040...0x30FF).contains(v) || (0x31F0...0x31FF).contains(v) {
                kanaCount += 1
            } else if (0xAC00...0xD7AF).contains(v) || (0x1100...0x11FF).contains(v) {
                hangulCount += 1
            } else if (0x0400...0x04FF).contains(v) {
                cyrillicCount += 1
            } else if (0x0E00...0x0E7F).contains(v) {
                thaiCount += 1
            } else if (0x0600...0x06FF).contains(v) || (0x0750...0x077F).contains(v) || (0x08A0...0x08FF).contains(v) {
                arabicCount += 1
            } else if (0x0590...0x05FF).contains(v) {
                hebrewCount += 1
            } else if (0x41...0x5A).contains(v) || (0x61...0x7A).contains(v) {
                latinCount += 1
            }
        }

        switch dev.kind {
        case .english:
            return false
        case .simplifiedChinese, .traditionalChinese:
            // Check Kana and other foreign scripts BEFORE Han ratio so Japanese with Kanji is translated.
            if kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hanCount > 0 && hanCount * 3 >= (hanCount + latinCount) {
                return false
            }
            if hanCount >= 2 && !hasEnglishGlueWords(proseOnly) {
                return false
            }
            return latinCount >= 4
        case .japanese:
            if hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if kanaCount >= 2 && ((kanaCount + hanCount) * 3 >= (kanaCount + hanCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4 || hanCount >= 2
        case .korean:
            if kanaCount >= 2 || hanCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hangulCount >= 2 && (hangulCount * 3 >= (hangulCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .russian, .ukrainian:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if cyrillicCount >= 2 && (cyrillicCount * 3 >= (cyrillicCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .thai:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if thaiCount >= 2 && (thaiCount * 3 >= (thaiCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .arabic:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if arabicCount >= 2 && (arabicCount * 3 >= (arabicCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .hebrew:
            if kanaCount >= 2 || hanCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || otherForeignCount >= 3 {
                return true
            }
            if hebrewCount >= 2 && (hebrewCount * 3 >= (hebrewCount + latinCount) || !hasEnglishGlueWords(proseOnly)) {
                return false
            }
            return latinCount >= 4
        case .turkish, .vietnamese, .brazilianPortuguese, .spanish, .german, .french, .indonesian, .italian, .polish, .malay, .otherNonEnglish:
            return latinCount >= 4 || hanCount >= 2 || kanaCount >= 2 || hangulCount >= 2 || cyrillicCount >= 3 || thaiCount >= 3 || arabicCount >= 3 || hebrewCount >= 3 || otherForeignCount >= 3
        }
    }

    public static func normalizeStepDetailCacheKind(_ kind: String) -> String {
        let clean = kind.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch clean {
        case "", "detail", "prose", "manual_reply", "tool_title", "thought", "artifact",
             "focus", "subagent", "task", "title", "side_question_title":
            return "text"
        default:
            return clean
        }
    }

    func detailCacheKey(kind: String, text: String) -> String {
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        let digest = SHA256.hash(data: Data(clean.utf8))
        let hex = digest.prefix(16).map { String(format: "%02x", $0) }.joined()
        return "\(Self.normalizeStepDetailCacheKind(kind))|\(deviceLanguage.bcp47Tag)|\(hex)"
    }

    func storeStepDetailCache(key: String, value: String) {
        if stepDetailCache[key] == nil {
            stepDetailCacheOrder.append(key)
        }
        stepDetailCache[key] = value
        if stepDetailCache.count > Self.stepDetailCacheMaxEntries {
            let dropCount = min(100, stepDetailCacheOrder.count)
            for k in stepDetailCacheOrder.prefix(dropCount) {
                stepDetailCache.removeValue(forKey: k)
            }
            stepDetailCacheOrder.removeFirst(dropCount)
        }
    }

    public func fetchTranslationLogs(
        limit: Int = 80,
        category: String = "",
        module: String = "",
        status: String = ""
    ) async {
        guard !AppSettings.shared.isDemoMode else { return }
        var queryItems: [(String, String)] = [("limit", "\(limit)")]
        if !category.isEmpty {
            queryItems.append(("category", category))
        }
        if !module.isEmpty {
            queryItems.append(("module", module))
        }
        if !status.isEmpty {
            queryItems.append(("status", status))
        }
        guard let req = makeRequest(path: "gateway/ai-assist/logs", queryItems: queryItems, method: "GET", timeout: 10.0) else { return }
        isLoadingTranslationLogs = true
        defer { isLoadingTranslationLogs = false }
        do {
            let (data, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(TranslationLogsResponse.self, from: data) {
                translationLogs = decoded.entries ?? []
                translationLogsTotal = decoded.total ?? translationLogs.count
                translationLogsByModule = decoded.byModule ?? [:]
            }
        } catch {}
    }

    public func clearTranslationLogs() async {
        guard !AppSettings.shared.isDemoMode else { return }
        guard let req = makeRequest(path: "gateway/ai-assist/logs", method: "DELETE", timeout: 10.0) else { return }
        do {
            let (_, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode) {
                translationLogs = []
                translationLogsTotal = 0
                translationLogsByModule = [:]
            }
        } catch {}
    }

    func manualReplyCacheKey(messageId: String, content: String) -> String {
        let clean = content.trimmingCharacters(in: .whitespacesAndNewlines)
        let digest = SHA256.hash(data: Data(clean.utf8))
        let hex = digest.prefix(16).map { String(format: "%02x", $0) }.joined()
        return "\(messageId)|\(deviceLanguage.bcp47Tag)|\(hex)"
    }

    func storeManualAgentReplyCache(key: String, value: String) {
        if manualAgentReplyCache[key] == nil {
            manualAgentReplyCacheOrder.append(key)
        }
        manualAgentReplyCache[key] = value
        if manualAgentReplyCache.count > Self.manualAgentReplyCacheMaxEntries {
            let dropCount = min(20, manualAgentReplyCacheOrder.count)
            for k in manualAgentReplyCacheOrder.prefix(dropCount) {
                manualAgentReplyCache.removeValue(forKey: k)
            }
            manualAgentReplyCacheOrder.removeFirst(dropCount)
        }
    }

    /// Returns a previously user-triggered manual translation for a specific agent reply message.
    /// Untouched bubbles never consult shared step-detail caches automatically.
    public func cachedManualAgentReplyTranslation(messageId: String, content: String) -> String? {
        guard isManualTranslateAvailable else { return nil }
        return manualAgentReplyCache[manualReplyCacheKey(messageId: messageId, content: content)]
    }

    public func cachedStepDetailTranslation(kind: String, text: String) -> String? {
        stepDetailCache[detailCacheKey(kind: kind, text: text)]
    }

    /// Translates an array of `(id, kind, text)` on demand when the user expands a step/thinking block or explicitly triggers manual translation.
    /// Hits local SHA-256 memory cache first and chunks uncached items safely within gateway payload caps.
    public func translateStepDetailsOnDemand(
        items: [(id: String, kind: String, text: String)],
        force: Bool = false,
        sourceModule: String? = nil,
        cascadeId: String? = nil,
        allowAnyContentGate: Bool = false,
        allowLiveStatusGate: Bool = false,
        allowSwarmGate: Bool = false,
        allowVoiceSummaryGate: Bool = false,
        allowManualGate: Bool = false
    ) async -> [String: String] {
        let gateOpen: Bool = {
            if allowManualGate { return isManualTranslateAvailable }
            if allowVoiceSummaryGate { return isVoiceSummaryTranslateActive }
            if allowSwarmGate { return isSwarmTranslateActive }
            if allowLiveStatusGate { return isLiveStatusTranslateActive }
            return allowAnyContentGate ? isAnyContentTranslateActive : isStepDetailTranslateActive
        }()
        guard gateOpen else { return [:] }

        let now = Date()
        var resolved: [String: String] = [:]
        var uncachedEntries: [(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)] = []
        var uncachedIndexByKey: [String: Int] = [:]
        var awaitingEntries: [(id: String, cacheKey: String, task: Task<Void, Never>)] = []

        for entry in items {
            let clean = entry.text.trimmingCharacters(in: .whitespacesAndNewlines)
            guard Self.needsStepDetailTranslation(clean) else { continue }
            let cKey = detailCacheKey(kind: entry.kind, text: clean)
            if !force, let hit = stepDetailCache[cKey] {
                resolved[entry.id] = hit
                continue
            }
            if !force {
                if let failUntil = stepDetailFailedUntil[cKey], now < failUntil {
                    continue
                }
                if let inflight = stepDetailInFlightTasks[cKey] {
                    awaitingEntries.append((id: entry.id, cacheKey: cKey, task: inflight))
                    continue
                }
            }
            if let idx = uncachedIndexByKey[cKey] {
                uncachedEntries[idx].extraIds.append(entry.id)
            } else {
                uncachedIndexByKey[cKey] = uncachedEntries.count
                uncachedEntries.append((id: entry.id, extraIds: [], kind: entry.kind, text: clean, cacheKey: cKey))
            }
        }

        if !uncachedEntries.isEmpty {
            // Pack up to 12 items / 4200 chars per request to minimize prompt-header & RPC overhead.
            var chunks: [[(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)]] = []
            var curChunk: [(id: String, extraIds: [String], kind: String, text: String, cacheKey: String)] = []
            var curChars = 0
            for item in uncachedEntries {
                let len = item.text.count
                if !curChunk.isEmpty && (curChunk.count >= Self.stepDetailChunkMaxItems || curChars + len > Self.stepDetailChunkMaxChars) {
                    chunks.append(curChunk)
                    curChunk = []
                    curChars = 0
                }
                curChunk.append(item)
                curChars += len
            }
            if !curChunk.isEmpty {
                chunks.append(curChunk)
            }

            struct TranslateResp: Decodable {
                let translations: [String: String]?
            }

            let targetLangTag = deviceLanguage.bcp47Tag
            let keysOwned = uncachedEntries.map(\.cacheKey)
            let batchTask = Task { @MainActor in
                defer {
                    for k in keysOwned {
                        self.stepDetailInFlightTasks.removeValue(forKey: k)
                    }
                    if self.stepDetailFailedUntil.count > 800 {
                        let pruneNow = Date()
                        self.stepDetailFailedUntil = self.stepDetailFailedUntil.filter { $0.value > pruneNow }
                    }
                }
                for chunk in chunks {
                    let stillOpen: Bool = {
                        if allowManualGate { return self.isManualTranslateAvailable }
                        if allowVoiceSummaryGate { return self.isVoiceSummaryTranslateActive }
                        if allowSwarmGate { return self.isSwarmTranslateActive }
                        if allowLiveStatusGate { return self.isLiveStatusTranslateActive }
                        return allowAnyContentGate ? self.isAnyContentTranslateActive : self.isStepDetailTranslateActive
                    }()
                    guard !Task.isCancelled, stillOpen else { break }
                    guard var req = self.makeRequest(path: "gateway/ai-assist/translate", method: "POST", timeout: 24.0) else {
                        break
                    }
                    let reqItems: [[String: String]] = chunk.map { entry in
                        ["id": entry.id, "kind": entry.kind, "text": entry.text]
                    }
                    var payload: [String: Any] = [
                        "items": reqItems,
                        "targetLang": targetLangTag,
                        "force": force,
                        "client": "ios"
                    ]
                    if let sourceModule, !sourceModule.isEmpty {
                        payload["sourceModule"] = sourceModule
                    }
                    if let cascadeId, !cascadeId.isEmpty {
                        payload["cascadeId"] = cascadeId
                    }
                    guard let bodyData = try? JSONSerialization.data(withJSONObject: payload) else { continue }
                    req.setValue("application/json", forHTTPHeaderField: "Content-Type")
                    req.httpBody = bodyData

                    var decodedMap: [String: String]? = nil
                    do {
                        let (data, resp) = try await NetworkTransport.shared.send(request: req)
                        guard !Task.isCancelled else { break }
                        if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                           let decoded = try? JSONDecoder().decode(TranslateResp.self, from: data) {
                            decodedMap = decoded.translations ?? [:]
                        }
                    } catch {
                        // Transient translation error; record short client-side negative backoff below.
                    }

                    guard !Task.isCancelled else { break }
                    let failExp = Date().addingTimeInterval(Self.stepDetailFailBackoffSeconds)
                    for entry in chunk {
                        if let rawTr = decodedMap?[entry.id] {
                            let cleanTr = rawTr.trimmingCharacters(in: .whitespacesAndNewlines)
                            if !cleanTr.isEmpty {
                                self.storeStepDetailCache(key: entry.cacheKey, value: cleanTr)
                                self.stepDetailFailedUntil.removeValue(forKey: entry.cacheKey)
                                continue
                            }
                        }
                        self.stepDetailFailedUntil[entry.cacheKey] = failExp
                    }
                }
            }

            for k in keysOwned {
                stepDetailInFlightTasks[k] = batchTask
            }
            await batchTask.value
            for entry in uncachedEntries {
                if let hit = stepDetailCache[entry.cacheKey] {
                    resolved[entry.id] = hit
                    for extraId in entry.extraIds {
                        resolved[extraId] = hit
                    }
                }
            }
        }

        if !awaitingEntries.isEmpty {
            for a in awaitingEntries {
                await a.task.value
            }
            for a in awaitingEntries {
                if let hit = stepDetailCache[a.cacheKey] {
                    resolved[a.id] = hit
                }
            }
        }
        return resolved
    }

    enum MarkdownLinePlan {
        case passthrough(String)
        case proseLine(prefix: String, id: String, core: String, original: String)
        case tableRow(indent: String, cells: [(id: String?, raw: String)], original: String)
    }

    static func splitMarkdownPrefixAndCore(_ line: String) -> (prefix: String, core: String) {
        var idx = line.startIndex
        let end = line.endIndex

        func consumeSpaces() {
            while idx < end && (line[idx] == " " || line[idx] == "\t") {
                idx = line.index(after: idx)
            }
        }

        consumeSpaces()

        // Blockquotes: one or more leading `>` markers
        while idx < end && line[idx] == ">" {
            idx = line.index(after: idx)
            consumeSpaces()
        }

        // ATX Heading: `#`..`######` followed by space
        var hashEnd = idx
        var hashCount = 0
        while hashEnd < end && line[hashEnd] == "#" && hashCount < 6 {
            hashEnd = line.index(after: hashEnd)
            hashCount += 1
        }
        if hashCount > 0 && hashEnd < end && (line[hashEnd] == " " || line[hashEnd] == "\t") {
            idx = hashEnd
            consumeSpaces()
            return (String(line[..<idx]), String(line[idx...]))
        }

        // Unordered list (`- `, `* `, `+ `) + optional task checkbox (`[ ] `, `[x] `)
        if idx < end && (line[idx] == "-" || line[idx] == "*" || line[idx] == "+") {
            let next = line.index(after: idx)
            if next < end && (line[next] == " " || line[next] == "\t") {
                idx = next
                consumeSpaces()
                let rem = line[idx...]
                if rem.hasPrefix("[ ] ") || rem.hasPrefix("[x] ") || rem.hasPrefix("[X] ") {
                    idx = line.index(idx, offsetBy: 4)
                    consumeSpaces()
                }
                return (String(line[..<idx]), String(line[idx...]))
            }
        }

        // Ordered list (`1. ` or `1) `)
        var numEnd = idx
        var digitCount = 0
        while numEnd < end && line[numEnd].isNumber && digitCount < 6 {
            numEnd = line.index(after: numEnd)
            digitCount += 1
        }
        if digitCount > 0 && numEnd < end && (line[numEnd] == "." || line[numEnd] == ")") {
            let afterPunct = line.index(after: numEnd)
            if afterPunct < end && (line[afterPunct] == " " || line[afterPunct] == "\t") {
                idx = afterPunct
                consumeSpaces()
                return (String(line[..<idx]), String(line[idx...]))
            }
        }

        return (String(line[..<idx]), String(line[idx...]))
    }

    static func buildMarkdownLinePlans(_ markdown: String) -> (plans: [MarkdownLinePlan], items: [(id: String, text: String)]) {
        let rawLines = markdown.components(separatedBy: "\n")
        var plans: [MarkdownLinePlan] = []
        plans.reserveCapacity(rawLines.count)
        var items: [(id: String, text: String)] = []

        var inFence = false
        var activeFence = ""
        var pendingPlainLines: [String] = []
        var pendingPlainOriginals: [String] = []
        var pendingPlainStartIdx = 0
        var pendingPlainChars = 0

        func flushPendingPlainParagraph() {
            guard !pendingPlainLines.isEmpty else { return }
            let joinedCore = pendingPlainLines.joined(separator: "\n")
            let joinedOrig = pendingPlainOriginals.joined(separator: "\n")
            let lid = "ln_\(pendingPlainStartIdx)"
            plans.append(.proseLine(prefix: "", id: lid, core: joinedCore, original: joinedOrig))
            items.append((id: lid, text: joinedCore))
            pendingPlainLines.removeAll(keepingCapacity: true)
            pendingPlainOriginals.removeAll(keepingCapacity: true)
            pendingPlainChars = 0
        }

        for (lineIdx, line) in rawLines.enumerated() {
            let trimmed = line.trimmingCharacters(in: .whitespaces)
            if trimmed.hasPrefix("```") || trimmed.hasPrefix("~~~") {
                flushPendingPlainParagraph()
                let marker = trimmed.hasPrefix("```") ? "```" : "~~~"
                if !inFence {
                    inFence = true
                    activeFence = marker
                } else if trimmed.hasPrefix(activeFence) {
                    inFence = false
                    activeFence = ""
                }
                plans.append(.passthrough(line))
                continue
            }
            if inFence || trimmed.isEmpty {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }
            // Horizontal rules (`---`, `***`, `___`) or standalone Markdown images
            if trimmed.count >= 3
                && trimmed.allSatisfy({ $0 == "-" || $0 == "*" || $0 == "_" || $0 == " " })
                && !trimmed.contains(where: { $0.isLetter || $0.isNumber }) {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }
            if trimmed.hasPrefix("![") && trimmed.hasSuffix(")") {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
                continue
            }

            // Markdown table rows (`| col1 | col2 |`)
            if trimmed.hasPrefix("|") && trimmed.hasSuffix("|") && trimmed.count >= 3 {
                flushPendingPlainParagraph()
                let escaped = trimmed.replacingOccurrences(of: "\\|", with: "\u{E000}")
                var rawParts = escaped.split(separator: "|", omittingEmptySubsequences: false).map(String.init)
                if !rawParts.isEmpty { rawParts.removeFirst() }
                if !rawParts.isEmpty { rawParts.removeLast() }
                let isSeparator = !rawParts.isEmpty && rawParts.allSatisfy { part in
                    let s = part.trimmingCharacters(in: .whitespaces)
                    return !s.isEmpty && s.allSatisfy({ $0 == "-" || $0 == ":" || $0 == " " })
                }
                if isSeparator {
                    plans.append(.passthrough(line))
                    continue
                }
                let leadingIndent = String(line.prefix(while: { $0 == " " || $0 == "\t" }))
                var cellEntries: [(id: String?, raw: String)] = []
                var rowHasTranslatable = false
                for (colIdx, rawPart) in rawParts.enumerated() {
                    let restored = rawPart.replacingOccurrences(of: "\u{E000}", with: "\\|")
                    let cleanCell = restored.trimmingCharacters(in: .whitespaces)
                    if needsStepDetailTranslation(cleanCell) {
                        let cid = "tc_\(lineIdx)_\(colIdx)"
                        cellEntries.append((id: cid, raw: cleanCell))
                        items.append((id: cid, text: cleanCell))
                        rowHasTranslatable = true
                    } else {
                        cellEntries.append((id: nil, raw: cleanCell))
                    }
                }
                if rowHasTranslatable {
                    plans.append(.tableRow(indent: leadingIndent, cells: cellEntries, original: line))
                } else {
                    plans.append(.passthrough(line))
                }
                continue
            }

            let (prefix, core) = splitMarkdownPrefixAndCore(line)
            let cleanCore = core.trimmingCharacters(in: .whitespacesAndNewlines)
            if needsStepDetailTranslation(cleanCore) {
                // Coalesce consecutive plain prose lines (empty prefix) into a single paragraph item
                // so wrapped prose doesn't multiply JSON/token overhead line by line.
                if prefix.isEmpty {
                    if !pendingPlainLines.isEmpty && pendingPlainChars + cleanCore.count + 1 > 1200 {
                        flushPendingPlainParagraph()
                    }
                    if pendingPlainLines.isEmpty {
                        pendingPlainStartIdx = lineIdx
                    }
                    pendingPlainLines.append(cleanCore)
                    pendingPlainOriginals.append(line)
                    pendingPlainChars += cleanCore.count + 1
                } else {
                    flushPendingPlainParagraph()
                    let lid = "ln_\(lineIdx)"
                    plans.append(.proseLine(prefix: prefix, id: lid, core: cleanCore, original: line))
                    items.append((id: lid, text: cleanCore))
                }
            } else {
                flushPendingPlainParagraph()
                plans.append(.passthrough(line))
            }
        }
        flushPendingPlainParagraph()
        return (plans, items)
    }

    static func assembleMarkdownPlans(_ plans: [MarkdownLinePlan], resolved: [String: String]) -> String? {
        var anyApplied = false
        var outLines: [String] = []
        outLines.reserveCapacity(plans.count)
        for plan in plans {
            switch plan {
            case .passthrough(let line):
                outLines.append(line)
            case .proseLine(let prefix, let id, _, let original):
                if let tr = resolved[id]?.trimmingCharacters(in: .whitespacesAndNewlines), !tr.isEmpty {
                    outLines.append(prefix + tr)
                    anyApplied = true
                } else {
                    outLines.append(original)
                }
            case .tableRow(let indent, let cells, let original):
                var rowApplied = false
                let rendered = cells.map { cell -> String in
                    if let cid = cell.id, let tr = resolved[cid]?.trimmingCharacters(in: .whitespacesAndNewlines), !tr.isEmpty {
                        rowApplied = true
                        return tr.replacingOccurrences(of: "|", with: "\\|")
                    }
                    return cell.raw
                }
                if rowApplied {
                    anyApplied = true
                    outLines.append("\(indent)| " + rendered.joined(separator: " | ") + " |")
                } else {
                    outLines.append(original)
                }
            }
        }
        return anyApplied ? outLines.joined(separator: "\n") : nil
    }

    /// Synchronous 0ms cache lookup for Markdown prose in execution steps (inline thoughts & Markdown artifacts),
    /// gated strictly by `stepDetailTranslateEnabled`.
    public func cachedMarkdownProseTranslation(_ markdown: String, kind: String = "artifact") -> String? {
        guard isStepDetailTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        var resolved: [String: String] = [:]
        for item in items {
            if let hit = cachedStepDetailTranslation(kind: kind, text: item.text) {
                resolved[item.id] = hit
            }
        }
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates Markdown prose line-by-line / cell-by-cell for inline thoughts & Markdown artifacts
    /// while preserving fenced code blocks, headings, lists, and table layout. Gated strictly by `stepDetailTranslateEnabled`.
    public func translateMarkdownProseOnDemand(
        _ markdown: String,
        kind: String = "artifact",
        sourceModule: String,
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isStepDetailTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: kind, text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId
        )
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Explicit user-triggered translation for a single agent reply bubble ("翻译此条").
    /// Never runs automatically; persists per-(messageId, content) in memory so scroll recycling preserves the user's choice.
    public func translateAgentReplyManually(
        _ markdown: String,
        messageId: String,
        cascadeId: String? = nil
    ) async -> String? {
        guard isManualTranslateAvailable else { return nil }
        let key = manualReplyCacheKey(messageId: messageId, content: markdown)
        if let hit = manualAgentReplyCache[key], !hit.isEmpty {
            return hit
        }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: "manual_reply", text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: false,
            sourceModule: "ios.agent_reply_manual",
            cascadeId: cascadeId,
            allowManualGate: true
        )
        guard !resolved.isEmpty,
              let assembled = Self.assembleMarkdownPlans(plans, resolved: resolved),
              !assembled.isEmpty else {
            return nil
        }
        storeManualAgentReplyCache(key: key, value: assembled)
        return assembled
    }

    /// Synchronous 0ms cache lookup for Swarm board Markdown posts gated strictly by `swarmTranslateEnabled`.
    public func cachedSwarmMarkdownTranslation(_ markdown: String, kind: String = "swarm_board") -> String? {
        guard isSwarmTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        var resolved: [String: String] = [:]
        for item in items {
            if let hit = cachedStepDetailTranslation(kind: kind, text: item.text) {
                resolved[item.id] = hit
            }
        }
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates Swarm board Markdown posts on demand while preserving fenced code blocks, tables, lists, and @mentions.
    public func translateSwarmMarkdownOnDemand(
        _ markdown: String,
        kind: String = "swarm_board",
        sourceModule: String = "ios.swarm_board",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isSwarmTranslateActive else { return nil }
        let (plans, items) = Self.buildMarkdownLinePlans(markdown)
        guard !items.isEmpty else { return nil }
        let reqItems = items.map { (id: $0.id, kind: kind, text: $0.text) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowSwarmGate: true
        )
        guard !resolved.isEmpty else { return nil }
        return Self.assembleMarkdownPlans(plans, resolved: resolved)
    }

    /// Translates a short single Swarm text snippet (e.g. fallback member preview or stall banner) on demand.
    public func translateSwarmTextOnDemand(
        _ text: String,
        kind: String = "swarm",
        sourceModule: String = "ios.swarm_member",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> String? {
        guard isSwarmTranslateActive else { return nil }
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard Self.needsStepDetailTranslation(clean) else { return nil }
        let resolved = await translateStepDetailsOnDemand(
            items: [(id: "s0", kind: kind, text: clean)],
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowSwarmGate: true
        )
        return resolved["s0"]
    }

    /// Synchronous 0ms cache lookup for a voice call summary sentence/bullet gated strictly by `voiceSummaryTranslateEnabled`.
    public func cachedVoiceSummaryTranslation(_ text: String) -> String? {
        guard isVoiceSummaryTranslateActive else { return nil }
        let clean = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return nil }
        return cachedStepDetailTranslation(kind: "voice_summary", text: clean)
    }

    /// Lazily translates voice call summary lead + bullet points in a single batch call when the user expands a voice call bubble.
    public func translateVoiceSummaryOnDemand(
        lead: String?,
        points: [String],
        sourceModule: String = "ios.voice_summary_expand",
        cascadeId: String? = nil,
        force: Bool = false
    ) async -> (lead: String?, points: [String: String]) {
        guard isVoiceSummaryTranslateActive else { return (nil, [:]) }
        var reqItems: [(id: String, kind: String, text: String)] = []
        if let rawLead = lead?.trimmingCharacters(in: .whitespacesAndNewlines),
           !rawLead.isEmpty,
           Self.needsStepDetailTranslation(rawLead) {
            reqItems.append((id: "lead", kind: "voice_summary", text: rawLead))
        }
        var pointById: [(id: String, orig: String)] = []
        for (idx, pt) in points.enumerated() {
            let clean = pt.trimmingCharacters(in: .whitespacesAndNewlines)
            if !clean.isEmpty && Self.needsStepDetailTranslation(clean) {
                let id = "pt_\(idx)"
                reqItems.append((id: id, kind: "voice_summary", text: clean))
                pointById.append((id: id, orig: clean))
            }
        }
        guard !reqItems.isEmpty else { return (nil, [:]) }
        let resolved = await translateStepDetailsOnDemand(
            items: reqItems,
            force: force,
            sourceModule: sourceModule,
            cascadeId: cascadeId,
            allowVoiceSummaryGate: true
        )
        var translatedPoints: [String: String] = [:]
        for entry in pointById {
            if let tr = resolved[entry.id], !tr.isEmpty {
                translatedPoints[entry.orig] = tr
            }
        }
        return (resolved["lead"], translatedPoints)
    }

    public func setNextPromptEnabled(_ enabled: Bool) async {
        let prev = prefs
        var next = prefs
        next.nextPromptEnabled = enabled
        await patchPrefs(optimistic: next, previous: prev, body: ["nextPromptEnabled": enabled])
    }

    public func setPostCompactRehydrateEnabled(_ enabled: Bool) async {
        let prev = prefs
        var next = prefs
        next.postCompactRehydrateEnabled = enabled
        await patchPrefs(optimistic: next, previous: prev, body: ["postCompactRehydrateEnabled": enabled])
    }

    public func updateAutoCompactPrefs(
        mode: String? = nil,
        thresholdPercent: Int? = nil,
        thresholdTokens: Int64? = nil,
        settleSec: Int? = nil,
        idleEnabled: Bool? = nil,
        idleMinutes: Int? = nil,
        idleMinTokens: Int64? = nil
    ) async {
        let prev = prefs
        var next = prefs
        var body: [String: Any] = [:]
        if let mode {
            let norm = (mode == "notify" || mode == "auto") ? mode : "off"
            next.autoCompactMode = norm
            body["autoCompactMode"] = norm
        }
        if let thresholdPercent {
            next.autoCompactThresholdPercent = thresholdPercent
            body["autoCompactThresholdPercent"] = thresholdPercent
        }
        if let thresholdTokens {
            next.autoCompactThresholdTokens = thresholdTokens
            body["autoCompactThresholdTokens"] = thresholdTokens
        }
        if let settleSec {
            next.autoCompactSettleSec = settleSec
            body["autoCompactSettleSec"] = settleSec
        }
        if let idleEnabled {
            next.autoCompactIdleEnabled = idleEnabled
            body["autoCompactIdleEnabled"] = idleEnabled
        }
        if let idleMinutes {
            next.autoCompactIdleMinutes = idleMinutes
            body["autoCompactIdleMinutes"] = idleMinutes
        }
        if let idleMinTokens {
            next.autoCompactIdleMinTokens = idleMinTokens
            body["autoCompactIdleMinTokens"] = idleMinTokens
        }
        guard !body.isEmpty else { return }
        await patchPrefs(optimistic: next, previous: prev, body: body)
    }

    public func setDictationTrailingPunctuation(_ enabled: Bool) async {
        let prev = prefs
        var next = prefs
        next.dictationTrailingPunctuation = enabled
        await patchPrefs(optimistic: next, previous: prev, body: ["dictationTrailingPunctuation": enabled])
    }

    public func setPostCompactRehydrateScope(_ scope: String, paths: [String]) async {
        let normalized = (scope == "include" || scope == "exclude") ? scope : "all"
        if !isFlushingRehydrateScope {
            rehydrateScopeCommittedPrefs = prefs
        }
        var optimistic = prefs
        optimistic.postCompactRehydrateScope = normalized == "all" ? nil : normalized
        optimistic.postCompactRehydratePaths = paths.isEmpty ? nil : paths
        self.prefs = optimistic
        self.syncError = nil
        pendingRehydrateScopeUpdate = (scope: normalized, paths: paths)

        guard !isFlushingRehydrateScope else { return }
        isFlushingRehydrateScope = true
        defer {
            isFlushingRehydrateScope = false
            rehydrateScopeCommittedPrefs = nil
        }

        while let queued = pendingRehydrateScopeUpdate {
            pendingRehydrateScopeUpdate = nil
            let body: [String: Any] = [
                "postCompactRehydrateScope": queued.scope,
                "postCompactRehydratePaths": queued.paths,
            ]
            guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: 8.0),
                  let data = try? JSONSerialization.data(withJSONObject: body) else {
                break
            }
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = data

            do {
                let (respData, resp) = try await NetworkTransport.shared.send(request: req)
                if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
                   let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: respData) {
                    applyStatus(decoded)
                    rehydrateScopeCommittedPrefs = self.prefs
                    if let nextQueued = pendingRehydrateScopeUpdate {
                        var nextOptimistic = self.prefs
                        nextOptimistic.postCompactRehydrateScope = nextQueued.scope == "all" ? nil : nextQueued.scope
                        nextOptimistic.postCompactRehydratePaths = nextQueued.paths.isEmpty ? nil : nextQueued.paths
                        self.prefs = nextOptimistic
                    }
                } else {
                    struct ErrorBody: Decodable { let error: String? }
                    let errMsg: String
                    if let parsed = try? JSONDecoder().decode(ErrorBody.self, from: respData),
                       let msg = parsed.error, !msg.isEmpty {
                        errMsg = msg
                    } else {
                        errMsg = String(localized: "同步失败，请稍后重试")
                    }
                    if pendingRehydrateScopeUpdate == nil {
                        if let committed = rehydrateScopeCommittedPrefs {
                            self.prefs = committed
                        }
                        self.syncError = errMsg
                        break
                    }
                }
            } catch {
                if pendingRehydrateScopeUpdate == nil {
                    if let committed = rehydrateScopeCommittedPrefs {
                        self.prefs = committed
                    }
                    self.syncError = String(localized: "同步失败，请检查网关连接")
                    break
                }
            }
        }
    }

    /// Saves custom engine mode / endpoint / model / API key, optionally running a live connectivity check.
    /// Pass `newApiKey: nil` to preserve any already-saved key on the gateway, or `""` to explicitly clear it.
    @discardableResult
    public func updateCustomEngine(
        target: AIAssistChannelTarget = .assist,
        followPrimary: Bool = false,
        mode: AIAssistEngineMode,
        baseURL: String,
        model: String,
        newApiKey: String?,
        translationProtocol: String? = nil,
        testConnection: Bool = false
    ) async -> Bool {
        if target == .translation && engineSchemaVersion < 2 && !followPrimary {
            self.syncError = String(localized: "当前宿主机网关版本较旧，暂不支持独立配置翻译通道；请先升级宿主机网关，或在「智能辅助」中配置主引擎。")
            return false
        }
        let prev = prefs
        var next = prefs
        var body: [String: Any] = [:]

        if target == .translation {
            if followPrimary {
                next.translateEngineMode = nil
                next.translationProtocol = nil
                body["translateEngineMode"] = "inherit"
            } else if mode == .builtin {
                next.translateEngineMode = mode.rawValue
                next.translationProtocol = nil
                body["translateEngineMode"] = mode.rawValue
            } else {
                let spec = providerSpec(for: mode)
                let usesBaseUrl = spec?.effectiveUsesBaseUrl ?? !mode.isFreeMachine
                let usesModel = spec?.effectiveUsesModel ?? (!mode.isTranslationOnly || mode == .openaiMT)
                let acceptsApiKey = spec?.effectiveAcceptsApiKey ?? !mode.isFreeMachine
                let requiresApiKey = spec?.effectiveRequiresApiKey ?? (acceptsApiKey && mode != .deeplx && mode != .libretranslate && mode != .openaiMT)
                let isTranslationOnly = spec?.isTranslationOnly ?? mode.isTranslationOnly

                var effectiveBaseURL = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
                let trimmedModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
                let isClearingKey = (newApiKey != nil && newApiKey!.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                if mode == .deepl && isClearingKey && effectiveBaseURL.isEmpty {
                    let activeURL = (!prefs.translateFollowsPrimary && prefs.resolvedTranslateEngineMode == .deepl)
                        ? (prefs.translateCustomBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        : ""
                    if !activeURL.isEmpty {
                        effectiveBaseURL = activeURL
                    } else {
                        let slot = clearKeySlotKey(mode: .deepl, baseURL: "")
                        let parts = slot.split(separator: "|", maxSplits: 1)
                        effectiveBaseURL = parts.count == 2 ? String(parts[1]) : "https://api.deepl.com"
                    }
                }

                if isTranslationOnly && !isClearingKey {
                    let isKeyPair = spec?.usesKeyPairCredentials ?? (mode == .youdao)
                    let missingURL = usesBaseUrl && (spec?.defaultBaseUrl ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && effectiveBaseURL.isEmpty
                    let missingModel = usesModel && (spec?.defaultModel ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && trimmedModel.isEmpty
                    let missingKey = requiresApiKey && newApiKey == nil && savedMaskedKey(for: mode, baseURL: effectiveBaseURL, target: .translation, useActiveFallback: false) == nil
                    if missingURL || missingModel || missingKey {
                        let providerName = (mode == .openaiMT || mode == .youdao) ? mode.displayTitle : (spec?.name ?? mode.displayTitle)
                        self.lastTestSucceeded = false
                        if isKeyPair && missingKey && !missingURL && !missingModel {
                            self.lastTestMessage = "\(providerName) · \(String(localized: "需要同时填写应用 ID 和应用密钥"))"
                        } else {
                            let fieldLabel = missingURL ? "Base URL" : (missingModel ? "Model ID" : "API Key")
                            self.lastTestMessage = "\(providerName) · \(fieldLabel) · \(String(localized: "必填"))"
                        }
                        return false
                    }
                }

                next.translateEngineMode = mode.rawValue
                body["translateEngineMode"] = mode.rawValue
                if usesBaseUrl {
                    next.translateCustomBaseUrl = effectiveBaseURL
                    body["translateCustomBaseUrl"] = effectiveBaseURL
                } else {
                    next.translateCustomBaseUrl = ""
                }
                if usesModel {
                    next.translateCustomModel = trimmedModel
                    body["translateCustomModel"] = trimmedModel
                } else {
                    next.translateCustomModel = ""
                }
                if mode == .openaiMT {
                    let rawProto = (translationProtocol ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
                    let effectiveProto = rawProto.isEmpty ? "auto" : rawProto
                    next.translationProtocol = effectiveProto == "auto" ? nil : effectiveProto
                    body["translationProtocol"] = effectiveProto
                } else {
                    next.translationProtocol = nil
                }
                if acceptsApiKey, let key = newApiKey {
                    body["translateCustomApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
                }
            }
            if testConnection {
                body["testTarget"] = "translate"
            }
        } else {
            if mode == .builtin {
                next.engineMode = mode.rawValue
                body["engineMode"] = mode.rawValue
            } else {
                next.engineMode = mode.rawValue
                next.customBaseUrl = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
                next.customModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
                body["engineMode"] = mode.rawValue
                body["customBaseUrl"] = next.customBaseUrl ?? ""
                body["customModel"] = next.customModel ?? ""
                if let key = newApiKey {
                    body["customApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
                }
            }
            if testConnection {
                body["testTarget"] = "assist"
            }
        }

        if testConnection {
            body["testConnection"] = true
            isTestingConnection = true
        }
        lastTestSucceeded = nil
        lastTestMessage = nil
        defer {
            if testConnection {
                isTestingConnection = false
            }
        }
        return await patchPrefs(
            optimistic: next,
            previous: prev,
            body: body,
            timeout: testConnection ? 22.0 : 8.0
        )
    }

    @discardableResult
    public func updateDictationEngine(
        mode: String,
        baseURL: String,
        model: String,
        language: String,
        prompt: String? = nil,
        newApiKey: String?,
        refineEnabled: Bool? = nil,
        refineEngineMode: String? = nil,
        refineBaseURL: String? = nil,
        refineModel: String? = nil,
        newRefineApiKey: String? = nil,
        testConnection: Bool = false,
        testTarget: String = "dictation"
    ) async -> Bool {
        let normalizedMode = mode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "openai_stt"
            ? "openai_stt"
            : "builtin"
        let trimmedURL = baseURL.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedModel = model.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedLang = language.trimmingCharacters(in: .whitespacesAndNewlines)

        if normalizedMode == "openai_stt" && trimmedURL.isEmpty {
            self.lastTestSucceeded = false
            self.lastTestMessage = String(localized: "请先填写自定义 STT 的 Base URL")
            return false
        }

        let prev = prefs
        var next = prefs
        var body: [String: Any] = [
            "dictationEngineMode": normalizedMode,
            "dictationLanguage": trimmedLang
        ]
        next.dictationEngineMode = normalizedMode
        next.dictationLanguage = trimmedLang
        if normalizedMode == "openai_stt" {
            next.dictationBaseUrl = trimmedURL
            next.dictationModel = trimmedModel
            body["dictationBaseUrl"] = trimmedURL
            body["dictationModel"] = trimmedModel
            if let key = newApiKey {
                body["dictationApiKey"] = key.trimmingCharacters(in: .whitespacesAndNewlines)
            }
        }
        if let prompt {
            let trimmedPrompt = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
            next.dictationPrompt = trimmedPrompt
            body["dictationPrompt"] = trimmedPrompt
        }
        if let refineEnabled {
            next.dictationRefineEnabled = refineEnabled
            body["dictationRefineEnabled"] = refineEnabled
        }
        if let refineEngineMode {
            let normRefineMode = refineEngineMode.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() == "custom" ? "custom" : ""
            next.dictationRefineEngineMode = normRefineMode
            body["dictationRefineEngineMode"] = normRefineMode
        }
        if let refineBaseURL {
            let u = refineBaseURL.trimmingCharacters(in: .whitespacesAndNewlines)
            next.dictationRefineBaseUrl = u
            body["dictationRefineBaseUrl"] = u
        }
        if let refineModel {
            let m = refineModel.trimmingCharacters(in: .whitespacesAndNewlines)
            next.dictationRefineModel = m
            body["dictationRefineModel"] = m
        }
        if let newRefineApiKey {
            body["dictationRefineApiKey"] = newRefineApiKey.trimmingCharacters(in: .whitespacesAndNewlines)
        }
        if testConnection {
            body["testConnection"] = true
            body["testTarget"] = testTarget
            isTestingConnection = true
        }
        lastTestSucceeded = nil
        lastTestMessage = nil
        defer {
            if testConnection {
                isTestingConnection = false
            }
        }
        return await patchPrefs(
            optimistic: next,
            previous: prev,
            body: body,
            timeout: testConnection ? 22.0 : 8.0
        )
    }

    @discardableResult
    func patchPrefs(
        optimistic: AIAssistPrefsPayload,
        previous: AIAssistPrefsPayload,
        body: [String: Any],
        timeout: TimeInterval = 8.0
    ) async -> Bool {
        self.prefs = optimistic
        self.syncError = nil

        guard var req = makeRequest(path: "gateway/ai-assist/prefs", method: "POST", timeout: timeout) else { return false }
        guard let data = try? JSONSerialization.data(withJSONObject: body) else { return false }
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.httpBody = data

        do {
            let (respData, resp) = try await NetworkTransport.shared.send(request: req)
            if let http = resp as? HTTPURLResponse, (200...299).contains(http.statusCode),
               let decoded = try? JSONDecoder().decode(AIAssistStatusPayload.self, from: respData) {
                applyStatus(decoded)
                return true
            } else {
                self.prefs = previous
                struct ErrorBody: Decodable { let error: String? }
                if let parsed = try? JSONDecoder().decode(ErrorBody.self, from: respData),
                   let msg = parsed.error, !msg.isEmpty {
                    self.syncError = msg
                } else {
                    self.syncError = String(localized: "同步失败，请稍后重试")
                }
                return false
            }
        } catch {
            self.prefs = previous
            self.syncError = String(localized: "同步失败，请检查网关连接")
            return false
        }
    }
}
