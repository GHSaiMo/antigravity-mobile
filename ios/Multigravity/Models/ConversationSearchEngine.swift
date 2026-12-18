import Foundation

/// Builds thread-safe searchable documents from `ConversationTurn` / `ChatMessage` models
/// so `ConversationSearchMatcher` can run off the main actor with zero UI lag.
public enum ConversationSearchEngine {
    public struct IndexedConversation: Sendable, Hashable {
        public let documents: [ConversationSearchDocument]
        public let hasUnloadedTurns: Bool

        public init(documents: [ConversationSearchDocument], hasUnloadedTurns: Bool) {
            self.documents = documents
            self.hasUnloadedTurns = hasUnloadedTurns
        }
    }

    public static func index(turns: [ConversationTurn]) -> IndexedConversation {
        var documents: [ConversationSearchDocument] = []
        documents.reserveCapacity(turns.reduce(0) { $0 + max(1, $1.messages.count) })
        var hasUnloaded = false

        for turn in turns {
            if !turn.isLoaded {
                hasUnloaded = true
            }
            if turn.messages.isEmpty {
                let outlineFields = extractOutlineFields(from: turn)
                if !outlineFields.isEmpty {
                    documents.append(
                        ConversationSearchDocument(
                            id: "\(turn.id)-outline",
                            turnIndex: turn.turnIndex,
                            turnId: turn.id,
                            messageId: nil,
                            fields: outlineFields,
                            timestamp: turn.timestamp,
                            modelName: turn.modelName
                        )
                    )
                }
                continue
            }

            for (msgOffset, message) in turn.messages.enumerated() {
                let fields = extractFields(from: message)
                guard !fields.isEmpty else { continue }
                documents.append(
                    ConversationSearchDocument(
                        id: "\(turn.id)-\(message.id)-\(msgOffset)",
                        turnIndex: turn.turnIndex,
                        turnId: turn.id,
                        messageId: message.id,
                        fields: fields,
                        timestamp: message.timestamp ?? turn.timestamp,
                        modelName: message.modelName ?? turn.modelName
                    )
                )
            }
        }

        return IndexedConversation(documents: documents, hasUnloadedTurns: hasUnloaded)
    }

    public static func search(
        query: String,
        turns: [ConversationTurn],
        maxSnippetLength: Int = 140
    ) -> ConversationSearchSummary {
        let indexed = index(turns: turns)
        return ConversationSearchMatcher.search(
            query: query,
            documents: indexed.documents,
            hasUnloadedTurns: indexed.hasUnloadedTurns,
            maxSnippetLength: maxSnippetLength
        )
    }

    private static func extractOutlineFields(from turn: ConversationTurn) -> [ConversationSearchField] {
        var fields: [ConversationSearchField] = []
        let summary = turn.promptSummary.trimmingCharacters(in: .whitespacesAndNewlines)
        if !summary.isEmpty {
            fields.append(ConversationSearchField(source: .outline, text: summary))
        }
        if !turn.artifacts.isEmpty {
            let text = turn.artifacts
                .flatMap { [$0.title, $0.summary ?? "", $0.uri] }
                .filter { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                .joined(separator: " ")
            if !text.isEmpty {
                fields.append(ConversationSearchField(source: .artifact, text: text))
            }
        }
        if !turn.toolNames.isEmpty {
            let text = turn.toolNames.joined(separator: " ")
            if !text.isEmpty {
                fields.append(ConversationSearchField(source: .tool, text: text))
            }
        }
        return fields
    }

    private static func extractFields(from message: ChatMessage) -> [ConversationSearchField] {
        var fields: [ConversationSearchField] = []

        func appendField(_ source: ConversationSearchSource, _ raw: String?) {
            guard let raw = raw else { return }
            let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { return }
            fields.append(ConversationSearchField(source: source, text: trimmed))
        }

        // 1. Primary body content by sender role.
        switch message.sender {
        case .user:
            appendField(.user, message.content)
            if let quotes = message.quotes, !quotes.isEmpty {
                let quoteText = quotes
                    .flatMap { [$0.displayLabel ?? $0.label ?? "", $0.content] }
                    .filter { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                    .joined(separator: " ")
                appendField(.user, quoteText)
            }
            if let cmds = message.slashCommands, !cmds.isEmpty {
                let cmdText = cmds.map { "/\($0.name)" }.joined(separator: " ")
                appendField(.user, cmdText)
            }
        case .agent:
            appendField(.agent, message.content)
        case .error:
            appendField(.error, message.content)
        case .toolBatch:
            appendField(.tool, message.content)
        case .subagent:
            appendField(.subagent, message.content)
            if let sub = message.subagent {
                let parts = [sub.title, sub.role, sub.prompt, sub.typeName]
                    .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
                    .filter { !$0.isEmpty }
                appendField(.subagent, parts.joined(separator: " · "))
            }
        case .workflow:
            appendField(.workflow, message.content)
            if let wf = message.workflow {
                var parts: [String] = []
                if let desc = wf.description { parts.append(desc) }
                if let path = wf.scriptPath { parts.append(path) }
                if let output = wf.output { parts.append(output) }
                if let err = wf.error { parts.append(err) }
                parts.append(contentsOf: wf.logs)
                for phase in wf.phases {
                    parts.append(phase.name)
                    parts.append(contentsOf: phase.logs)
                    for sub in phase.subagents {
                        if let title = sub.title { parts.append(title) }
                        if let role = sub.role { parts.append(role) }
                    }
                }
                appendField(.workflow, parts.filter { !$0.isEmpty }.joined(separator: " "))
            }
        case .stepPlan:
            appendField(.stepPlan, message.content)
            if let plan = message.stepPlan {
                let titles = plan.items.map(\.title).filter { !$0.isEmpty }.joined(separator: " · ")
                appendField(.stepPlan, titles)
            }
        case .answeredQuestion:
            appendField(.answeredQuestion, message.content)
            if let qa = message.answeredQuestion {
                let parts = qa.items.flatMap { entry -> [String] in
                    var segs = [entry.question]
                    segs.append(contentsOf: entry.answers)
                    if !entry.writeIn.isEmpty { segs.append(entry.writeIn) }
                    return segs
                }.filter { !$0.isEmpty }
                appendField(.answeredQuestion, parts.joined(separator: " · "))
            }
        }

        // 2. Voice chat summary & transcript lines.
        if let vc = message.voiceChat {
            var parts: [String] = []
            if let summary = vc.summary { parts.append(summary) }
            if let points = vc.summaryPoints { parts.append(contentsOf: points) }
            if let lines = vc.lines { parts.append(contentsOf: lines.map(\.text)) }
            appendField(.voice, parts.filter { !$0.isEmpty }.joined(separator: " "))
        }

        // 3. Artifacts attached to this message.
        if !message.artifacts.isEmpty {
            let artText = message.artifacts
                .flatMap { [$0.title, $0.summary ?? "", $0.uri] }
                .filter { !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty }
                .joined(separator: " ")
            appendField(.artifact, artText)
        }

        // 4. Tool details, commands, file paths, outputs, and errors.
        if let focus = message.focusText {
            appendField(.tool, focus)
        }
        if let details = message.toolDetails, !details.isEmpty {
            var detailChunks: [String] = []
            detailChunks.reserveCapacity(details.count * 2)
            for item in details {
                let headerParts = [item.title, item.name, item.fileName, item.summary, item.command, item.fileUri]
                    .compactMap { $0?.trimmingCharacters(in: .whitespacesAndNewlines) }
                    .filter { !$0.isEmpty }
                if !headerParts.isEmpty {
                    detailChunks.append(headerParts.joined(separator: " "))
                }
                if let err = item.errorText, !err.isEmpty {
                    detailChunks.append(err)
                }
                if let out = item.output, !out.isEmpty {
                    detailChunks.append(out)
                }
                if let md = item.markdown, !md.isEmpty {
                    detailChunks.append(md)
                }
            }
            appendField(.tool, detailChunks.joined(separator: "\n"))
        } else if !message.toolNames.isEmpty {
            appendField(.tool, message.toolNames.joined(separator: " "))
        }

        // 5. Thinking / reasoning blocks.
        if let thinking = message.thinking {
            appendField(.thinking, thinking)
        }
        if let blocks = message.thinkingBlocks, !blocks.isEmpty {
            let joined = blocks.map(\.text).filter { !$0.isEmpty }.joined(separator: "\n")
            appendField(.thinking, joined)
        }

        return fields
    }
}
