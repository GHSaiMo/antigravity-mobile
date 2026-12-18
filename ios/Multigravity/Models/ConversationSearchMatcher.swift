import Foundation

/// Source classification for an in-conversation keyword search match.
public nonisolated enum ConversationSearchSource: String, Sendable, Hashable {
    case user
    case agent
    case thinking
    case tool
    case error
    case artifact
    case subagent
    case workflow
    case stepPlan
    case answeredQuestion
    case voice
    case outline
}

/// Character-index range inside a normalized search snippet (half-open `[start, end)`).
public nonisolated struct ConversationSearchRange: Sendable, Hashable {
    public let start: Int
    public let end: Int

    public init(start: Int, end: Int) {
        self.start = start
        self.end = end
    }
}

/// Extracted contextual snippet around a match along with highlight ranges and hit count.
public nonisolated struct ConversationSearchSnippet: Sendable, Hashable {
    public let text: String
    public let highlights: [ConversationSearchRange]
    public let hitCount: Int

    public init(text: String, highlights: [ConversationSearchRange], hitCount: Int) {
        self.text = text
        self.highlights = highlights
        self.hitCount = hitCount
    }
}

/// One searchable text field belonging to a message or unloaded outline turn.
public nonisolated struct ConversationSearchField: Sendable, Hashable {
    public let source: ConversationSearchSource
    public let text: String

    public init(source: ConversationSearchSource, text: String) {
        self.source = source
        self.text = text
    }
}

/// Flattened, thread-safe searchable representation of a single message (or unloaded turn summary).
public nonisolated struct ConversationSearchDocument: Sendable, Hashable {
    public let id: String
    public let turnIndex: Int
    public let turnId: String
    public let messageId: String?
    public let fields: [ConversationSearchField]
    public let timestamp: String?
    public let modelName: String?

    public init(
        id: String,
        turnIndex: Int,
        turnId: String,
        messageId: String?,
        fields: [ConversationSearchField],
        timestamp: String? = nil,
        modelName: String? = nil
    ) {
        self.id = id
        self.turnIndex = turnIndex
        self.turnId = turnId
        self.messageId = messageId
        self.fields = fields
        self.timestamp = timestamp
        self.modelName = modelName
    }
}

/// A single matched message (or unloaded outline turn) returned to the UI.
public nonisolated struct ConversationSearchHit: Identifiable, Sendable, Hashable {
    public let id: String
    public let turnIndex: Int
    public let turnId: String
    public let messageId: String?
    public let source: ConversationSearchSource
    public let snippet: String
    public let highlights: [ConversationSearchRange]
    public let hitCount: Int
    public let timestamp: String?
    public let modelName: String?

    public init(
        id: String,
        turnIndex: Int,
        turnId: String,
        messageId: String?,
        source: ConversationSearchSource,
        snippet: String,
        highlights: [ConversationSearchRange],
        hitCount: Int,
        timestamp: String? = nil,
        modelName: String? = nil
    ) {
        self.id = id
        self.turnIndex = turnIndex
        self.turnId = turnId
        self.messageId = messageId
        self.source = source
        self.snippet = snippet
        self.highlights = highlights
        self.hitCount = hitCount
        self.timestamp = timestamp
        self.modelName = modelName
    }
}

/// Aggregated search outcome across all turns in the current conversation.
public nonisolated struct ConversationSearchSummary: Sendable, Hashable {
    public let query: String
    public let terms: [String]
    public let hits: [ConversationSearchHit]
    public let matchedTurnCount: Int
    public let hasUnloadedTurns: Bool

    public init(
        query: String,
        terms: [String],
        hits: [ConversationSearchHit],
        matchedTurnCount: Int,
        hasUnloadedTurns: Bool
    ) {
        self.query = query
        self.terms = terms
        self.hits = hits
        self.matchedTurnCount = matchedTurnCount
        self.hasUnloadedTurns = hasUnloadedTurns
    }
}

/// Pure, Foundation-only in-conversation keyword search and snippet highlighter.
public nonisolated enum ConversationSearchMatcher {
    private static let maxCountedHitsPerTerm = 99
    private static let rawWindowBeforeMatch = 140
    private static let rawWindowAfterMatch = 320
    private static let snippetLeadingContext = 32

    /// Splits a raw query into unique, case-insensitive non-empty keyword terms (AND semantics).
    public static func parseTerms(from query: String) -> [String] {
        let trimmed = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return [] }
        var seen: Set<String> = []
        var result: [String] = []
        for token in trimmed.components(separatedBy: .whitespacesAndNewlines) where !token.isEmpty {
            let key = token.lowercased()
            if seen.insert(key).inserted {
                result.append(token)
            }
        }
        return result
    }

    /// Searches all indexed documents for messages matching every parsed term (case-insensitive).
    public static func search(
        query: String,
        documents: [ConversationSearchDocument],
        hasUnloadedTurns: Bool = false,
        maxSnippetLength: Int = 140
    ) -> ConversationSearchSummary {
        let terms = parseTerms(from: query)
        guard !terms.isEmpty else {
            return ConversationSearchSummary(
                query: query,
                terms: [],
                hits: [],
                matchedTurnCount: 0,
                hasUnloadedTurns: hasUnloadedTurns
            )
        }

        var hits: [ConversationSearchHit] = []
        var matchedTurns: Set<Int> = []

        for doc in documents {
            guard !doc.fields.isEmpty else { continue }
            guard let matched = matchDocument(doc, terms: terms, maxSnippetLength: maxSnippetLength) else {
                continue
            }
            matchedTurns.insert(doc.turnIndex)
            hits.append(matched)
        }

        return ConversationSearchSummary(
            query: query,
            terms: terms,
            hits: hits,
            matchedTurnCount: matchedTurns.count,
            hasUnloadedTurns: hasUnloadedTurns
        )
    }

    private static func matchDocument(
        _ doc: ConversationSearchDocument,
        terms: [String],
        maxSnippetLength: Int
    ) -> ConversationSearchHit? {
        // 1. Prefer a single field that contains every query term.
        for field in doc.fields {
            guard allTermsPresent(terms, in: field.text) else { continue }
            if let snippet = buildSnippet(in: field.text, terms: terms, maxLength: maxSnippetLength) {
                return ConversationSearchHit(
                    id: doc.id,
                    turnIndex: doc.turnIndex,
                    turnId: doc.turnId,
                    messageId: doc.messageId,
                    source: field.source,
                    snippet: snippet.text,
                    highlights: snippet.highlights,
                    hitCount: snippet.hitCount,
                    timestamp: doc.timestamp,
                    modelName: doc.modelName
                )
            }
        }

        // 2. For multi-term queries, allow terms to span across fields of the same message.
        guard terms.count > 1, doc.fields.count > 1 else { return nil }
        var firstMatchingField: ConversationSearchField? = nil
        for term in terms {
            var foundTerm = false
            for field in doc.fields {
                if field.text.range(of: term, options: [.caseInsensitive]) != nil {
                    foundTerm = true
                    if firstMatchingField == nil {
                        firstMatchingField = field
                    }
                    break
                }
            }
            if !foundTerm {
                return nil
            }
        }

        guard let primary = firstMatchingField else { return nil }
        let matchedTermsInPrimary = terms.filter { primary.text.range(of: $0, options: [.caseInsensitive]) != nil }
        guard let snippet = buildSnippet(
            in: primary.text,
            terms: matchedTermsInPrimary.isEmpty ? terms : matchedTermsInPrimary,
            maxLength: maxSnippetLength
        ) else {
            return nil
        }

        return ConversationSearchHit(
            id: doc.id,
            turnIndex: doc.turnIndex,
            turnId: doc.turnId,
            messageId: doc.messageId,
            source: primary.source,
            snippet: snippet.text,
            highlights: snippet.highlights,
            hitCount: 1,
            timestamp: doc.timestamp,
            modelName: doc.modelName
        )
    }

    private static func allTermsPresent(_ terms: [String], in text: String) -> Bool {
        guard !text.isEmpty else { return false }
        for term in terms {
            if text.range(of: term, options: [.caseInsensitive]) == nil {
                return false
            }
        }
        return true
    }

    /// Builds a normalized contextual snippet centered near the first match without normalizing huge inputs in full.
    public static func buildSnippet(
        in rawText: String,
        terms: [String],
        maxLength: Int = 140
    ) -> ConversationSearchSnippet? {
        guard !rawText.isEmpty, !terms.isEmpty else { return nil }
        let effectiveMax = max(24, maxLength)

        // Find the earliest match in rawText across all terms.
        var earliestMatch: Range<String.Index>? = nil
        for term in terms {
            if let r = rawText.range(of: term, options: [.caseInsensitive]) {
                if earliestMatch == nil || r.lowerBound < earliestMatch!.lowerBound {
                    earliestMatch = r
                }
            }
        }
        guard let firstRawMatch = earliestMatch else { return nil }

        // Slice a bounded raw window around the earliest match so megabyte tool logs stay fast.
        let sliceStart = rawText.index(
            firstRawMatch.lowerBound,
            offsetBy: -rawWindowBeforeMatch,
            limitedBy: rawText.startIndex
        ) ?? rawText.startIndex
        let sliceEnd = rawText.index(
            firstRawMatch.upperBound,
            offsetBy: rawWindowAfterMatch,
            limitedBy: rawText.endIndex
        ) ?? rawText.endIndex

        let hadLeadingRaw = sliceStart > rawText.startIndex
        let hadTrailingRaw = sliceEnd < rawText.endIndex

        let normalized = collapseWhitespace(rawText[sliceStart..<sliceEnd])
        guard !normalized.isEmpty else { return nil }

        // Find earliest match in normalized slice to position the display window cleanly.
        var normFirst: Range<String.Index>? = nil
        for term in terms {
            if let r = normalized.range(of: term, options: [.caseInsensitive]) {
                if normFirst == nil || r.lowerBound < normFirst!.lowerBound {
                    normFirst = r
                }
            }
        }

        let normCount = normalized.count
        var displayStart = normalized.startIndex
        var displayEnd = normalized.endIndex
        var truncatedLeft = hadLeadingRaw
        var truncatedRight = hadTrailingRaw

        if normCount > effectiveMax {
            if let matchRange = normFirst {
                let matchCharOffset = normalized.distance(from: normalized.startIndex, to: matchRange.lowerBound)
                let startChar = max(0, matchCharOffset - snippetLeadingContext)
                let endChar = min(normCount, startChar + effectiveMax)
                let adjustedStartChar = max(0, endChar - effectiveMax)
                displayStart = normalized.index(normalized.startIndex, offsetBy: adjustedStartChar)
                displayEnd = normalized.index(normalized.startIndex, offsetBy: endChar)
                if adjustedStartChar > 0 { truncatedLeft = true }
                if endChar < normCount { truncatedRight = true }
            } else {
                displayEnd = normalized.index(normalized.startIndex, offsetBy: effectiveMax)
                truncatedRight = true
            }
        }

        var snippetText = String(normalized[displayStart..<displayEnd]).trimmingCharacters(in: .whitespaces)
        if truncatedLeft {
            snippetText = "…" + snippetText
        }
        if truncatedRight {
            snippetText += "…"
        }

        let highlights = findHighlightRanges(in: snippetText, terms: terms)
        let hitCount = countOccurrences(of: terms, in: rawText)
        return ConversationSearchSnippet(text: snippetText, highlights: highlights, hitCount: max(1, hitCount))
    }

    /// Finds sorted, non-overlapping character-index ranges of all `terms` in `text`.
    public static func findHighlightRanges(in text: String, terms: [String]) -> [ConversationSearchRange] {
        guard !text.isEmpty, !terms.isEmpty else { return [] }
        var rawRanges: [(start: Int, end: Int)] = []

        for term in terms where !term.isEmpty {
            var searchStart = text.startIndex
            while searchStart < text.endIndex,
                  let found = text.range(of: term, options: [.caseInsensitive], range: searchStart..<text.endIndex) {
                let s = text.distance(from: text.startIndex, to: found.lowerBound)
                let e = text.distance(from: text.startIndex, to: found.upperBound)
                if e > s {
                    rawRanges.append((s, e))
                }
                searchStart = found.upperBound > searchStart ? found.upperBound : text.index(after: searchStart)
            }
        }

        guard !rawRanges.isEmpty else { return [] }
        rawRanges.sort { lhs, rhs in
            if lhs.start != rhs.start { return lhs.start < rhs.start }
            return (lhs.end - lhs.start) > (rhs.end - rhs.start)
        }

        var merged: [ConversationSearchRange] = []
        var cursorEnd = -1
        for item in rawRanges {
            if item.start >= cursorEnd {
                merged.append(ConversationSearchRange(start: item.start, end: item.end))
                cursorEnd = item.end
            }
        }
        return merged
    }

    private static func countOccurrences(of terms: [String], in text: String) -> Int {
        var minCount = Int.max
        for term in terms where !term.isEmpty {
            var count = 0
            var searchStart = text.startIndex
            while count < maxCountedHitsPerTerm,
                  searchStart < text.endIndex,
                  let found = text.range(of: term, options: [.caseInsensitive], range: searchStart..<text.endIndex) {
                count += 1
                searchStart = found.upperBound > searchStart ? found.upperBound : text.index(after: searchStart)
            }
            minCount = min(minCount, count)
        }
        return minCount == Int.max ? 1 : max(1, minCount)
    }

    private static func collapseWhitespace(_ input: Substring) -> String {
        var out = String()
        out.reserveCapacity(min(input.count, 512))
        var pendingSpace = false
        for ch in input {
            if ch.isWhitespace || ch.isNewline {
                if !out.isEmpty {
                    pendingSpace = true
                }
            } else {
                if pendingSpace {
                    out.append(" ")
                    pendingSpace = false
                }
                out.append(ch)
            }
        }
        return out
    }
}
