import SwiftUI
import Photos

public struct MessageBubbleView: View {
    @Environment(\.openURL) var openURL
    @Environment(\.isShareExport) var isShareExport
    public let message: ChatMessage
    public let isActiveToolBatch: Bool
    public let isActivePlan: Bool
    public let isStreaming: Bool
    public let isScheduledTaskPrompt: Bool
    public let deliveryStatus: MessageDeliveryStatus?
    public let previousTimestamp: String?
    public let onUndo: ((ChatMessage) -> Void)?
    let onExportMarkdown: (() -> Void)?
    let onCompact: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onStopWorkflow: (() async -> Void)?
    let onSelectSubagent: ((SubagentItem) -> Void)?
    let onFork: ((ChatMessage) -> Void)?
    let onNarrate: ((String) -> Void)?
    let onAskBtw: ((Int?, String) -> Void)?
    let onInsertToParent: ((String) -> Void)?
    let makeShareContext: (() -> ShareCardContext)?
    @State var showShareCard: Bool = false
    @State var isThinkingExpanded: Bool = false
    @State var isScheduledPromptExpanded: Bool = false
    @State var translatedAgentContent: String? = nil
    @State var showOriginalAgentContent: Bool = false
    @State var translatedInlineThinking: String? = nil
    @State var showOriginalInlineThinking: Bool = false
    
    @State var previewGallery: ImageGalleryData? = nil
    @State var previewVideoItem: DraftVideoPreviewItem? = nil
    @State var showTextSelectionSheet: Bool = false
    
    init(
        message: ChatMessage,
        isActiveToolBatch: Bool = false,
        isActivePlan: Bool = false,
        isStreaming: Bool = false,
        isScheduledTaskPrompt: Bool = false,
        deliveryStatus: MessageDeliveryStatus? = nil,
        previousTimestamp: String? = nil,
        onUndo: ((ChatMessage) -> Void)? = nil,
        onExportMarkdown: (() -> Void)? = nil,
        onCompact: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onStopWorkflow: (() async -> Void)? = nil,
        onSelectSubagent: ((SubagentItem) -> Void)? = nil,
        onFork: ((ChatMessage) -> Void)? = nil,
        onNarrate: ((String) -> Void)? = nil,
        onAskBtw: ((Int?, String) -> Void)? = nil,
        onInsertToParent: ((String) -> Void)? = nil,
        makeShareContext: (() -> ShareCardContext)? = nil
    ) {
        self.message = message
        self.isActiveToolBatch = isActiveToolBatch
        self.isActivePlan = isActivePlan
        self.isStreaming = isStreaming
        self.isScheduledTaskPrompt = isScheduledTaskPrompt
        self.deliveryStatus = deliveryStatus
        self.previousTimestamp = previousTimestamp
        self.onUndo = onUndo
        self.onExportMarkdown = onExportMarkdown
        self.onCompact = onCompact
        self.onStartNewSession = onStartNewSession
        self.onStopWorkflow = onStopWorkflow
        self.onSelectSubagent = onSelectSubagent
        self.onFork = onFork
        self.onNarrate = onNarrate
        self.onAskBtw = onAskBtw
        self.onInsertToParent = onInsertToParent
        self.makeShareContext = makeShareContext
    }
    
    public var body: some View {
        Group {
            switch message.sender {
            case .user:
                HStack(alignment: .bottom, spacing: 8) {
                    Spacer(minLength: 40)
                    userBubble
                }
            case .agent:
                HStack(alignment: .bottom, spacing: 8) {
                    agentBubble
                    Spacer(minLength: 20)
                }
            case .toolBatch(let count, let tools):
                if isActiveToolBatch {
                    activeToolBatchCard(count: count, tools: tools)
                } else if AppSettings.shared.shouldCollapseTools {
                    let effectiveOps = max(message.toolDetails?.count ?? 0, max(count, tools.count))
                    let compactLabel: String = {
                        if effectiveOps > 0 {
                            return String(localized: "已完成 \(effectiveOps) 项检索与命令操作")
                        }
                        let bestDur = message.thinkingBlocks?.last(where: { !($0.duration ?? "").isEmpty })?.duration ?? message.thinkingDuration
                        return DesktopToolSummaryFormatter.thinkingTitle(duration: bestDur, isRunning: false)
                    }()
                    HStack(spacing: 6) {
                        Image(systemName: effectiveOps > 0 ? "doc.text.magnifyingglass" : "brain.head.profile")
                            .font(.system(size: 10.5))
                            .foregroundColor(.secondary)
                        Text(compactLabel)
                            .font(.system(size: 11.5))
                            .foregroundColor(.secondary)
                        Spacer()
                    }
                    .padding(.vertical, 2)
                } else {
                    ToolBatchAccordionView(
                        count: count,
                        tools: tools,
                        thinking: message.thinking,
                        thinkingDuration: message.thinkingDuration,
                        thinkingBlocks: message.thinkingBlocks,
                        toolDetails: message.toolDetails,
                        scrollAnchorID: message.id
                    )
                }
            case .error:
                if message.isContextOverflow {
                    rescueOverflowCard
                } else {
                    errorCard
                }
            case .subagent:
                if let sa = message.subagent {
                    SubagentInlineCardView(item: sa)
                }
            case .workflow:
                if let wf = message.workflow {
                    WorkflowStageCardView(
                        workflow: wf,
                        onStopWorkflow: onStopWorkflow,
                        onSelectSubagent: onSelectSubagent
                    )
                }
            case .stepPlan:
                if let plan = message.stepPlan {
                    StepPlanCardView(
                        plan: plan,
                        isActivePlan: isActivePlan,
                        scrollAnchorID: message.id
                    )
                }
            case .answeredQuestion:
                if let qa = message.answeredQuestion, !qa.items.isEmpty {
                    AnsweredQuestionCardView(card: qa)
                } else if !message.content.isEmpty {
                    agentBubble
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 4)
        .fullScreenCover(item: $previewGallery) { gallery in
            ImageViewerSheet(gallery: gallery)
                .presentationBackground(.clear)
                .ignoresSafeArea()
        }
        .sheet(isPresented: $showShareCard, onDismiss: {
            AppReviewManager.shared.flushPendingPromptIfReady(delay: 0.9)
        }) {
            MessageShareCardSheet(
                message: message,
                context: makeShareContext?() ?? ShareCardContext(sessionTitle: "", modelName: nil, previousMessage: nil),
                extraImages: shareCardImages
            )
            .presentationDetents([.large])
            .presentationDragIndicator(.visible)
        }
        .fullScreenCover(item: $previewVideoItem) { videoItem in
            DraftVideoPreviewSheet(item: videoItem)
        }
        .sheet(isPresented: $showTextSelectionSheet) {
            TextSelectionSheet(
                title: String(localized: "选择文本"),
                content: agentPlainText
            )
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
        }
    }
}

extension MessageBubbleView {
    var bodyScale: CGFloat {
        isShareExport ? 1.0 : AppSettings.shared.fontSizeScale.bodyScale
    }

    var shareCardImages: [IdentifiableImage] {
        if case .user = message.sender { return userAttachmentItems }
        return fallbackAgentImageURLs.compactMap { URL(string: $0) }.map { IdentifiableImage(url: $0) }
    }
    
    @ViewBuilder
    var shareLongImageButton: some View {
        Button {
            showShareCard = true
        } label: {
            Label("分享长图", systemImage: "photo.badge.plus")
        }
    }
    
    var agentPlainText: String {
        let activeContent = displayedAgentContent
        let converted = MarkdownPlainText.convert(activeContent)
        return converted.isEmpty ? activeContent : converted
    }
    
    func copyWholeText(_ text: String) {
        let formatted = text.hasSuffix("\n") ? text : "\(text)\n"
        UIPasteboard.general.string = formatted
        UINotificationFeedbackGenerator().notificationOccurred(.success)
        CopiedHUD.show()
    }
}
