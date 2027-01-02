import SwiftUI
import Photos

struct BubbleShareCardPresentation: Identifiable {
    let id = UUID()
    let message: ChatMessage
    let context: ShareCardContext
    let extraImages: [IdentifiableImage]
}

struct BubbleTextSelectionPresentation: Identifiable {
    let id = UUID()
    let title: String
    let content: String
    let markdownContent: String?
    let stepIndex: Int?
    let canQuote: Bool
    let canSideQuestion: Bool

    init(
        title: String,
        content: String,
        markdownContent: String? = nil,
        stepIndex: Int? = nil,
        canQuote: Bool = true,
        canSideQuestion: Bool = false
    ) {
        self.title = title
        self.content = content
        self.markdownContent = markdownContent
        self.stepIndex = stepIndex
        self.canQuote = canQuote
        self.canSideQuestion = canSideQuestion
    }
}

public struct MessageBubbleView: View {
    @Environment(\.openURL) var openURL
    @Environment(\.isShareExport) var isShareExport
    @Environment(\.currentCascadeId) var currentCascadeId
    @Environment(\.colorScheme) var colorScheme
    @Environment(\.markdownAvailableWidth) var markdownAvailableWidth
    @Environment(\.chatStickyCollapseTracker) var stickyCollapseTracker
    @Environment(\.chatOuterRailLayout) var outerRailLayout
    public let message: ChatMessage
    public let isActiveToolBatch: Bool
    public let isActivePlan: Bool
    public let isStreaming: Bool
    public let isScheduledTaskPrompt: Bool
    public let deliveryStatus: MessageDeliveryStatus?
    public let onUndo: ((ChatMessage) -> Void)?
    let onExportMarkdown: ((String) -> Void)?
    let onCompact: (() -> Void)?
    let onStartNewSession: (() -> Void)?
    let onStopWorkflow: (() async -> Void)?
    let onSelectSubagent: ((SubagentItem) -> Void)?
    let onFork: ((ChatMessage) -> Void)?
    let onNarrate: ((String) -> Void)?
    let onAskBtw: ((Int?, String) -> Void)?
    let onInsertToParent: ((String) -> Void)?
    let onPromoteToStandalone: (() -> Void)?
    let isPromoteDisabled: Bool
    let isPromotingToStandalone: Bool
    let makeShareContext: (() -> ShareCardContext)?
    let onPreviewGallery: ((ImageGalleryData) -> Void)?
    let onPreviewVideo: ((DraftVideoPreviewItem) -> Void)?
    let onPresentShareCard: ((BubbleShareCardPresentation) -> Void)?
    let onPresentTextSelection: ((BubbleTextSelectionPresentation) -> Void)?
    let onQuoteSelection: ((String) -> Void)?
    let onSideQuestionSelection: ((Int?, String) -> Void)?
    let onShareFromHere: ((ChatMessage) -> Void)?
    @State var isThinkingExpanded: Bool = false
    @State var isScheduledPromptExpanded: Bool = false
    @State var isLongPromptExpanded: Bool = false
    @State var translatedInlineThinking: String? = nil
    @State var showOriginalInlineThinking: Bool = false
    
    init(
        message: ChatMessage,
        isActiveToolBatch: Bool = false,
        isActivePlan: Bool = false,
        isStreaming: Bool = false,
        isScheduledTaskPrompt: Bool = false,
        deliveryStatus: MessageDeliveryStatus? = nil,
        onUndo: ((ChatMessage) -> Void)? = nil,
        onExportMarkdown: ((String) -> Void)? = nil,
        onCompact: (() -> Void)? = nil,
        onStartNewSession: (() -> Void)? = nil,
        onStopWorkflow: (() async -> Void)? = nil,
        onSelectSubagent: ((SubagentItem) -> Void)? = nil,
        onFork: ((ChatMessage) -> Void)? = nil,
        onNarrate: ((String) -> Void)? = nil,
        onAskBtw: ((Int?, String) -> Void)? = nil,
        onInsertToParent: ((String) -> Void)? = nil,
        onPromoteToStandalone: (() -> Void)? = nil,
        isPromoteDisabled: Bool = false,
        isPromotingToStandalone: Bool = false,
        makeShareContext: (() -> ShareCardContext)? = nil,
        onPreviewGallery: ((ImageGalleryData) -> Void)? = nil,
        onPreviewVideo: ((DraftVideoPreviewItem) -> Void)? = nil,
        onPresentShareCard: ((BubbleShareCardPresentation) -> Void)? = nil,
        onPresentTextSelection: ((BubbleTextSelectionPresentation) -> Void)? = nil,
        onQuoteSelection: ((String) -> Void)? = nil,
        onSideQuestionSelection: ((Int?, String) -> Void)? = nil,
        onShareFromHere: ((ChatMessage) -> Void)? = nil
    ) {
        self.message = message
        self.isActiveToolBatch = isActiveToolBatch
        self.isActivePlan = isActivePlan
        self.isStreaming = isStreaming
        self.isScheduledTaskPrompt = isScheduledTaskPrompt
        self.deliveryStatus = deliveryStatus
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
        self.onPromoteToStandalone = onPromoteToStandalone
        self.isPromoteDisabled = isPromoteDisabled
        self.isPromotingToStandalone = isPromotingToStandalone
        self.makeShareContext = makeShareContext
        self.onPreviewGallery = onPreviewGallery
        self.onPreviewVideo = onPreviewVideo
        self.onPresentShareCard = onPresentShareCard
        self.onPresentTextSelection = onPresentTextSelection
        self.onQuoteSelection = onQuoteSelection
        self.onSideQuestionSelection = onSideQuestionSelection
        self.onShareFromHere = onShareFromHere
    }
    
    var effectiveRailLayout: ChatOuterRailLayoutMetrics {
        isShareExport ? .standard : outerRailLayout
    }

    public var body: some View {
        let railLayout = effectiveRailLayout
        Group {
            switch message.sender {
            case .user:
                HStack(alignment: .bottom, spacing: 8) {
                    Spacer(minLength: CGFloat(railLayout.userBubbleLeadingSpacerMin))
                    userBubble
                }
            case .agent:
                HStack(alignment: .bottom, spacing: CGFloat(railLayout.agentBubbleRowSpacing)) {
                    agentBubble
                    Spacer(minLength: CGFloat(railLayout.agentBubbleTrailingSpacerMin))
                }
            case .toolBatch(let count, let tools):
                if isActiveToolBatch {
                    activeToolBatchCard(count: count, tools: tools)
                } else if AppSettings.shared.shouldCollapseTools {
                    let effectiveOps = max(message.toolDetails?.count ?? 0, max(count, tools.count))
                    let compactLabel: String = {
                        if effectiveOps > 0 {
                            return String(localized: "已完成 \(effectiveOps) 项检索与命令操作", locale: AppUILanguage.westernDigitLocale)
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
        .padding(.horizontal, CGFloat(railLayout.messageRowHorizontalPadding))
        .padding(.vertical, 4)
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
    
    func presentShareLongImage() {
        let presentation = BubbleShareCardPresentation(
            message: message,
            context: makeShareContext?() ?? ShareCardContext(sessionTitle: "", modelName: nil, previousMessage: nil),
            extraImages: shareCardImages
        )
        onPresentShareCard?(presentation)
    }

    @ViewBuilder
    var shareLongImageButton: some View {
        Button {
            presentShareLongImage()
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
