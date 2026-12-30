import SwiftUI
import PhotosUI
import AVFoundation
import CryptoKit
import ImageIO

@MainActor
enum ChatComposerHardwareKeyHandler {
    private static let sendDebounceWindowSeconds: TimeInterval = 0.05

    static func triggerSendIfNotDebounced(
        viewModel: ChatViewModel,
        now: TimeInterval = CACurrentMediaTime(),
        action: () -> Void
    ) {
        if (now - viewModel.lastHardwareSendTriggerTime) < sendDebounceWindowSeconds {
            return
        }
        viewModel.lastHardwareSendTriggerTime = now
        action()
    }

    static func activeSlashMatch(
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Bool
    ) -> (match: SlashCommandFilter.SlashQueryMatch, cursorUTF16: Int)? {
        guard GatewayCompatStore.shared.isAvailable(GatewayFeature.slash),
              !viewModel.showMentionPicker,
              !isSlashPickerDismissed,
              !viewModel.isInputMarkedTextActive,
              viewModel.inputSelectionUTF16.length == 0 else {
            return nil
        }
        let len = (viewModel.inputText as NSString).length
        let loc = viewModel.inputSelectionUTF16.location
        let cursor = (loc >= 0 && loc <= len) ? loc : len
        guard let match = SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: cursor) else {
            return nil
        }
        return (match, cursor)
    }

    static func isPickerActive(
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Bool
    ) -> Bool {
        if viewModel.showMentionPicker {
            return true
        }
        return activeSlashMatch(viewModel: viewModel, isSlashPickerDismissed: isSlashPickerDismissed) != nil
    }

    private static func isBtwDraft(_ viewModel: ChatViewModel) -> Bool {
        let slashes = viewModel.selectedSlashCommands
        if slashes.count == 1 && slashes[0].name.lowercased() == "btw" {
            return true
        }
        if slashes.isEmpty {
            let trimmed = viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines)
            if SlashCommandFilter.parseTypedBtw(trimmed) != nil {
                return true
            }
        }
        return false
    }

    static func handle(
        event: ComposerHardwareKeyEvent,
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Binding<Bool>,
        onSelectWorkflow: (() -> Void)?,
        onSend: () -> Void,
        onAlternateSend: (() -> Void)?
    ) -> Bool {
        let isMentionOpen = viewModel.showMentionPicker
        let activeSlash = activeSlashMatch(
            viewModel: viewModel,
            isSlashPickerDismissed: isSlashPickerDismissed.wrappedValue
        )
        let filteredSlash: [SlashCommandOption] = activeSlash.map {
            SlashCommandFilter.filter(viewModel.slashCommands, query: $0.match.query)
        } ?? []
        let isSlashOpen = !isMentionOpen && activeSlash != nil
        let isPickerOpen = isMentionOpen || isSlashOpen
        let pickerItemCount = isMentionOpen ? viewModel.mentionCandidates.count : filteredSlash.count
        let isPickerLoading = isMentionOpen ? viewModel.isLoadingMentions : viewModel.isLoadingSlashCommands

        let hasSendableDraft = !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
        let isSendDisabled = viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
        let canAlternateSend = !isSendDisabled
            && onAlternateSend != nil
            && !viewModel.cascadeId.isEmpty
            && !viewModel.isDraftConversation
            && (viewModel.isActivelyRunning || !viewModel.queuedMessages.isEmpty)
            && !isBtwDraft(viewModel)

        guard let action = ChatKeyboardShortcutPolicy.resolveComposerKey(
            key: event.key,
            isRepeat: event.isRepeat,
            hasControl: event.hasControl,
            hasCommand: event.hasCommand,
            hasOption: event.hasOption,
            hasShift: event.hasShift,
            isMarkedTextActive: event.isMarkedTextActive,
            now: event.now,
            lastMarkedTextEndTime: event.lastMarkedTextEndTime,
            isPickerOpen: isPickerOpen,
            pickerItemCount: pickerItemCount,
            isPickerLoading: isPickerLoading,
            canAlternateSend: canAlternateSend,
            hasSendableDraft: !isSendDisabled
        ) else {
            return false
        }

        switch action {
        case .consumeNoop:
            return true
        case .sendDefault:
            triggerSendIfNotDebounced(viewModel: viewModel, now: event.now) {
                onSend()
            }
            return true
        case .sendAlternate:
            triggerSendIfNotDebounced(viewModel: viewModel, now: event.now) {
                if let onAlternateSend {
                    onAlternateSend()
                } else {
                    onSend()
                }
            }
            return true
        case .pickerMovePrev:
            if isMentionOpen {
                viewModel.mentionHighlightedIndex = PickerKeyboardNavigator.movePrevious(
                    current: viewModel.mentionHighlightedIndex,
                    itemCount: viewModel.mentionCandidates.count
                )
            } else {
                viewModel.slashHighlightedIndex = PickerKeyboardNavigator.movePrevious(
                    current: viewModel.slashHighlightedIndex,
                    itemCount: filteredSlash.count
                )
            }
            return true
        case .pickerMoveNext:
            if isMentionOpen {
                viewModel.mentionHighlightedIndex = PickerKeyboardNavigator.moveNext(
                    current: viewModel.mentionHighlightedIndex,
                    itemCount: viewModel.mentionCandidates.count
                )
            } else {
                viewModel.slashHighlightedIndex = PickerKeyboardNavigator.moveNext(
                    current: viewModel.slashHighlightedIndex,
                    itemCount: filteredSlash.count
                )
            }
            return true
        case .pickerConfirm:
            if isMentionOpen {
                guard let idx = PickerKeyboardNavigator.resolvedConfirmIndex(
                    current: viewModel.mentionHighlightedIndex,
                    itemCount: viewModel.mentionCandidates.count
                ) else {
                    return false
                }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                viewModel.selectMentionItem(viewModel.mentionCandidates[idx])
                return true
            } else {
                guard let activeSlash,
                      let idx = PickerKeyboardNavigator.resolvedConfirmIndex(
                          current: viewModel.slashHighlightedIndex,
                          itemCount: filteredSlash.count
                      ) else {
                    return false
                }
                let cmd = filteredSlash[idx]
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                isSlashPickerDismissed.wrappedValue = false
                viewModel.slashHighlightedIndex = nil
                if cmd.name.lowercased() == "workflow" {
                    viewModel.stripTrailingSlashQuery(cursorUTF16Offset: activeSlash.cursorUTF16)
                    onSelectWorkflow?()
                } else {
                    viewModel.selectSlashCommand(cmd, cursorUTF16Offset: activeSlash.cursorUTF16)
                }
                return true
            }
        case .pickerDismiss:
            if isMentionOpen {
                viewModel.closeMentionPicker(userDismissed: true)
            } else {
                viewModel.slashHighlightedIndex = nil
                withAnimation(.easeOut(duration: 0.18)) {
                    isSlashPickerDismissed.wrappedValue = true
                }
            }
            return true
        }
    }
}

struct ChatFloatingSlashPopupHost: View {
    @Bindable var viewModel: ChatViewModel
    var expandedComposerState: ChatExpandedComposerState? = nil
    @Binding var isSlashPickerDismissed: Bool
    let currentViewportHeight: CGFloat
    var onSelectWorkflow: (() -> Void)? = nil

    private var activeCursorOffset: Int? {
        guard !viewModel.isInputMarkedTextActive, viewModel.inputSelectionUTF16.length == 0 else {
            return nil
        }
        let len = (viewModel.inputText as NSString).length
        let loc = viewModel.inputSelectionUTF16.location
        guard loc >= 0 && loc <= len else { return len }
        return loc
    }

    var body: some View {
        if !(expandedComposerState?.isExpanded ?? false),
           GatewayCompatStore.shared.isAvailable(GatewayFeature.slash),
           !viewModel.showMentionPicker,
           !isSlashPickerDismissed,
           let cursor = activeCursorOffset,
           let slashMatch = SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: cursor) {
            let filteredCommands = SlashCommandFilter.filter(viewModel.slashCommands, query: slashMatch.query)
            let maxTotal = currentViewportHeight > 0 ? min(max(currentViewportHeight - 12, 120), 360) : 300
            let maxList = max(maxTotal - 46, 74)
            SlashCommandPickerView(
                commands: filteredCommands,
                selectedNames: Set(viewModel.selectedSlashCommands.map(\.name)),
                isLoading: viewModel.isLoadingSlashCommands,
                highlightedIndex: viewModel.slashHighlightedIndex,
                maxListHeight: maxList,
                onSelect: { cmd in
                    isSlashPickerDismissed = false
                    viewModel.slashHighlightedIndex = nil
                    if cmd.name.lowercased() == "workflow" {
                        viewModel.stripTrailingSlashQuery(cursorUTF16Offset: cursor)
                        onSelectWorkflow?()
                    } else {
                        viewModel.selectSlashCommand(cmd, cursorUTF16Offset: cursor)
                    }
                },
                onDismiss: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    viewModel.slashHighlightedIndex = nil
                    withAnimation(.easeOut(duration: 0.18)) {
                        isSlashPickerDismissed = true
                    }
                }
            )
            .padding(.horizontal, 12)
            .padding(.bottom, 8)
            .zIndex(100)
            .transition(
                .asymmetric(
                    insertion: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom)).combined(with: .offset(y: 6)),
                    removal: .opacity.combined(with: .scale(scale: 0.96, anchor: .bottom))
                )
            )
            .onAppear {
                viewModel.slashHighlightedIndex = nil
                viewModel.ensureSlashCommands()
            }
            .onChange(of: slashMatch.query) { _, _ in
                if viewModel.slashHighlightedIndex != nil {
                    viewModel.slashHighlightedIndex = nil
                }
            }
            .onChange(of: filteredCommands.count) { _, newCount in
                let clamped = PickerKeyboardNavigator.clampAfterListChange(
                    current: viewModel.slashHighlightedIndex,
                    itemCount: newCount
                )
                if viewModel.slashHighlightedIndex != clamped {
                    viewModel.slashHighlightedIndex = clamped
                }
            }
            .onDisappear {
                if viewModel.slashHighlightedIndex != nil {
                    viewModel.slashHighlightedIndex = nil
                }
            }
        }
    }
}

struct ChatComposerActionButton: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    var sendPickerState: SendSlidePickerState? = nil
    let compact: Bool
    let hasSendableDraft: Bool
    let isSendDisabled: Bool
    var isKeyboardShortcutActive: Bool = true
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    private var isBtwDraft: Bool {
        let slashes = viewModel.selectedSlashCommands
        if slashes.count == 1 && slashes[0].name.lowercased() == "btw" {
            return true
        }
        if slashes.isEmpty {
            let trimmed = viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines)
            if SlashCommandFilter.parseTypedBtw(trimmed) != nil {
                return true
            }
        }
        return false
    }

    private var canQueueDraft: Bool {
        !isSendDisabled
            && !viewModel.cascadeId.isEmpty
            && !viewModel.isDraftConversation
            && (viewModel.isActivelyRunning || !viewModel.queuedMessages.isEmpty)
            && !isBtwDraft
    }

    private var canScheduleDraft: Bool {
        ScheduledPromptAccessPolicy.canCreateScheduledPrompt(
            isSubagentSession: viewModel.isSubagentSession
        ) && !isBtwDraft
    }

    private var canAlternateSend: Bool {
        canQueueDraft && onAlternateSend != nil
    }

    private var slidePickerOptions: SendSlidePickerOptions {
        SendSlidePickerOptions(
            canQueue: canQueueDraft,
            canSchedule: canScheduleDraft,
            isImmediateDeliveryStrategy: viewModel.isImmediateDeliveryStrategy
        )
    }

    var body: some View {
        let diameter: CGFloat = compact ? 36 : 44
        let arrowSize: CGFloat = compact ? 15.5 : 18
        let stopSize: CGFloat = compact ? 13 : 15

        let showVoiceModeButton = (dictationManager.isDictating && dictationManager.triggerSource == .voiceButton)
            || (!voiceCall.isInCall
                && !hasSendableDraft
                && !viewModel.isSending
                && !viewModel.isActivelyRunning
                && AppSettings.shared.enableVoiceMode)

        if showVoiceModeButton {
            // 听写进行中保持同一分支挂载 VoiceModeButton，避免流式回字令 hasSendableDraft 变 true 后
            // 瞬间卸载按钮换上发送键，导致 DragGesture.onEnded 失火、松手后 DictationActiveBar 滞留。
            VoiceModeButton(
                diameter: diameter,
                isDictating: dictationManager.isDictating && dictationManager.triggerSource == .voiceButton,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: { onStartDictation(.voiceButton, true) },
                onStopDictation: {
                    if dictationManager.isDictating {
                        dictationManager.stop()
                    }
                }
            )
            .transition(.scale.combined(with: .opacity))
        } else if voiceCall.isInCall && !hasSendableDraft {
            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                voiceCall.endCall()
            } label: {
                ZStack {
                    Circle()
                        .fill(Color.red)
                        .frame(width: diameter, height: diameter)
                        .shadow(color: Color.red.opacity(0.28), radius: 4, x: 0, y: 2)

                    Image(systemName: "phone.down.fill")
                        .font(.system(size: compact ? 14 : 16, weight: .bold))
                        .foregroundColor(.white)
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel("挂断实时语音通话")
            .transition(.scale.combined(with: .opacity))
        } else if hasSendableDraft {
            SendHoldActionButton(
                diameter: diameter,
                arrowSize: arrowSize,
                isDisabled: isSendDisabled,
                canAlternateSend: canAlternateSend,
                slidePickerOptions: slidePickerOptions,
                pickerState: sendPickerState,
                isKeyboardShortcutActive: isKeyboardShortcutActive,
                isMarkedTextActive: viewModel.isInputMarkedTextActive,
                onSend: onSend,
                onAlternateSend: onAlternateSend,
                onSelectSlideAction: onSelectSlideAction,
                onKeyboardSend: {
                    ChatComposerHardwareKeyHandler.triggerSendIfNotDebounced(viewModel: viewModel) {
                        onSend()
                    }
                },
                onKeyboardAlternateSend: {
                    ChatComposerHardwareKeyHandler.triggerSendIfNotDebounced(viewModel: viewModel) {
                        if canAlternateSend, let onAlternateSend {
                            onAlternateSend()
                        } else {
                            onSend()
                        }
                    }
                }
            )
            .transition(.scale.combined(with: .opacity))
        } else if viewModel.isSending || (viewModel.isActivelyRunning && viewModel.isPostSendStopGuarded) {
            // 发送后的短暂防误触保护态（0.65s）：吞掉手指连点/二次回弹点击，防止把刚发出的消息误点成停止
            Button(action: {}) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.18), lineWidth: 0.8)
                        )

                    if viewModel.isSending {
                        ProgressView()
                            .controlSize(.small)
                            .tint(.indigo)
                    } else {
                        Image(systemName: "stop.fill")
                            .font(.system(size: stopSize, weight: .bold))
                            .foregroundColor(.secondary.opacity(0.38))
                    }
                }
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "消息发送中"))
            .transition(.scale.combined(with: .opacity))
        } else if !viewModel.isActivelyRunning && !AppSettings.shared.enableVoiceMode {
            Button(action: onSend) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: .tertiarySystemFill))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.22), lineWidth: 0.8)
                        )

                    Image(systemName: "arrow.up")
                        .font(.system(size: arrowSize, weight: .semibold))
                        .foregroundColor(Color(uiColor: .tertiaryLabel))
                }
            }
            .disabled(true)
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        } else {
            Button(action: onCancel) {
                ZStack {
                    Circle()
                        .fill(Color(uiColor: compact ? .tertiarySystemFill : .secondarySystemBackground))
                        .frame(width: diameter, height: diameter)
                        .overlay(
                            Circle()
                                .stroke(Color.secondary.opacity(0.25), lineWidth: 0.8)
                        )

                    Image(systemName: "stop.fill")
                        .font(.system(size: stopSize, weight: .bold))
                        .foregroundColor(.red)
                }
            }
            .buttonStyle(.plain)
            .transition(.scale.combined(with: .opacity))
        }
    }
}

struct SendHoldActionButton: View {
    @Environment(\.colorScheme) private var colorScheme
    let diameter: CGFloat
    let arrowSize: CGFloat
    let isDisabled: Bool
    let canAlternateSend: Bool
    let slidePickerOptions: SendSlidePickerOptions
    var pickerState: SendSlidePickerState? = nil
    var isKeyboardShortcutActive: Bool = true
    var isMarkedTextActive: Bool = false
    let onSend: () -> Void
    let onAlternateSend: (() -> Void)?
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    var onKeyboardSend: (() -> Void)? = nil
    var onKeyboardAlternateSend: (() -> Void)? = nil

    @State private var isPressing = false

    private var activeHoveredAction: SendSlideAction? {
        guard let pickerState, pickerState.isPresented else { return nil }
        return pickerState.hoveredAction
    }

    private var activeFillColor: Color {
        if isDisabled {
            return Color(uiColor: .tertiarySystemFill)
        }
        if let hovered = activeHoveredAction {
            return hovered.accentColor(for: colorScheme)
        }
        return Color.indigo
    }

    private var activeIconName: String {
        if let hovered = activeHoveredAction {
            return hovered.iconName
        }
        return "arrow.up"
    }

    private var activeAccessibilityLabel: String {
        if pickerState != nil && onSelectSlideAction != nil {
            return String(localized: "发送，长按上滑选择发送方式")
        }
        return String(localized: "发送")
    }

    private var isPickerLongPressEnabled: Bool {
        !isDisabled && pickerState != nil && onSelectSlideAction != nil
    }

    var body: some View {
        let isHeldOrOpen = isPressing || (pickerState?.isPresented == true)
        ZStack {
            Circle()
                .fill(activeFillColor)
                .frame(width: diameter, height: diameter)
                .overlay(
                    Circle()
                        .stroke(Color.secondary.opacity(isDisabled ? 0.22 : 0), lineWidth: 0.8)
                )

            Image(systemName: activeIconName)
                .font(.system(size: activeHoveredAction != nil ? max(13, arrowSize - 1) : arrowSize, weight: .semibold))
                .foregroundColor(isDisabled ? Color(uiColor: .tertiaryLabel) : .white)
        }
        .scaleEffect(isHeldOrOpen ? 0.94 : 1.0)
        .animation(.easeOut(duration: 0.12), value: isHeldOrOpen)
        .animation(.easeOut(duration: 0.12), value: activeHoveredAction)
        .frame(width: diameter, height: diameter)
        .contentShape(Circle())
        .background {
            // Preserve iPad / hardware keyboard shortcuts without adding visible chrome
            if isKeyboardShortcutActive {
                Group {
                    Button(action: {
                        guard !isDisabled, !isMarkedTextActive else { return }
                        (onKeyboardSend ?? onSend)()
                    }) { EmptyView() }
                    .keyboardShortcut(.return, modifiers: .command)

                    Button(action: {
                        guard !isDisabled, !isMarkedTextActive else { return }
                        (onKeyboardSend ?? onSend)()
                    }) { EmptyView() }
                    .keyboardShortcut(.return, modifiers: .control)

                    Button(action: {
                        guard !isDisabled, !isMarkedTextActive else { return }
                        if let onKeyboardAlternateSend {
                            onKeyboardAlternateSend()
                        } else if canAlternateSend, let onAlternateSend {
                            onAlternateSend()
                        } else {
                            onSend()
                        }
                    }) { EmptyView() }
                    .keyboardShortcut(.return, modifiers: [.command, .shift])

                    Button(action: {
                        guard !isDisabled, !isMarkedTextActive else { return }
                        if let onKeyboardAlternateSend {
                            onKeyboardAlternateSend()
                        } else if canAlternateSend, let onAlternateSend {
                            onAlternateSend()
                        } else {
                            onSend()
                        }
                    }) { EmptyView() }
                    .keyboardShortcut(.return, modifiers: [.control, .shift])
                }
                .frame(width: 0, height: 0)
                .opacity(0)
                .allowsHitTesting(false)
                .accessibilityHidden(true)
            }
        }
        .overlay {
            if let pickerState, let onSelectSlideAction {
                ChipLongPressSlideGestureOverlay(
                    isLongPressEnabled: isPickerLongPressEnabled,
                    deferPressFeedbackInScrollView: false,
                    minimumPressDuration: 0.22,
                    anchorRectProvider: { pickerState.anchorRect },
                    coordinateSpaceViewProvider: { pickerState.rootCoordinateView },
                    onLongPressAnchorResolved: { rect in
                        pickerState.anchorRect = rect
                    },
                    onPressingChanged: { pressing in
                        isPressing = !isDisabled && pressing
                    },
                    onTap: {
                        guard !isDisabled else { return }
                        if pickerState.isPresented {
                            pickerState.dismiss()
                        } else {
                            onSend()
                        }
                    },
                    onLongPressBegan: { point in
                        guard !isDisabled else { return }
                        if !pickerState.isPresented {
                            pickerState.open(options: slidePickerOptions)
                        }
                        pickerState.updateDrag(at: point)
                    },
                    onLongPressChanged: { point in
                        pickerState.updateDrag(at: point)
                    },
                    onLongPressEnded: {
                        pickerState.endDrag(onSelect: onSelectSlideAction)
                    },
                    onLongPressCancelled: {
                        pickerState.dismiss()
                    }
                )
                .allowsHitTesting(!isDisabled)
            } else {
                Button {
                    guard !isDisabled else { return }
                    onSend()
                } label: {
                    Color.clear
                }
                .disabled(isDisabled)
                .buttonStyle(.plain)
            }
        }
        .onChange(of: isDisabled) { _, disabled in
            if disabled {
                isPressing = false
                if pickerState?.isPresented == true {
                    pickerState?.dismiss()
                }
            }
        }
        .accessibilityElement(children: .ignore)
        .accessibilityAddTraits(.isButton)
        .accessibilityLabel(activeAccessibilityLabel)
        .accessibilityAction {
            guard !isDisabled else { return }
            onSend()
        }
        .accessibilityAction(named: String(localized: "立即发送")) {
            guard !isDisabled else { return }
            if let onSelectSlideAction {
                onSelectSlideAction(.immediate)
            } else {
                onSend()
            }
        }
        .accessibilityAction(named: String(localized: "队列发送")) {
            guard !isDisabled, slidePickerOptions.isEnabled(.queue), let onSelectSlideAction else { return }
            onSelectSlideAction(.queue)
        }
        .accessibilityAction(named: String(localized: "定时发送")) {
            guard !isDisabled, slidePickerOptions.isEnabled(.schedule), let onSelectSlideAction else { return }
            onSelectSlideAction(.schedule)
        }
    }
}

struct ComposerGlassCardBackground<S: Shape>: View {
    @Environment(\.colorScheme) private var colorScheme
    let shape: S

    var body: some View {
        // 使用纯几何 Shape 填充替代全尺寸实时 .ultraThinMaterial + 复合视图阴影，
        // 消除 120Hz 滚动时的全屏离屏高斯模糊与透明通道阴影重算。
        shape.fill(
            colorScheme == .dark
                ? Color(red: 0.115, green: 0.12, blue: 0.14)
                : Color(uiColor: .secondarySystemGroupedBackground)
        )
    }
}

struct ComposerGlassCardBorder<S: InsettableShape>: View {
    @Environment(\.colorScheme) private var colorScheme
    let shape: S

    var body: some View {
        shape
            .strokeBorder(
                LinearGradient(
                    colors: colorScheme == .dark
                        ? [Color.white.opacity(0.18), Color.white.opacity(0.07)]
                        : [Color.black.opacity(0.10), Color.black.opacity(0.05)],
                    startPoint: .topLeading,
                    endPoint: .bottomTrailing
                ),
                lineWidth: 0.85
            )
            .allowsHitTesting(false)
    }
}

/// 仅在存在 Continue / Proceed 或 AI 建议气泡时才挂载在输入框毛玻璃卡片上方，平时高度为 0。
struct ChatContextualTopStripHost: View {
    @Bindable var viewModel: ChatViewModel
    @Binding var isInputFocused: Bool
    let maxChipWidth: CGFloat
    let onContinue: () -> Void
    let onInsertContinue: () -> Void
    let onProceed: () -> Void
    let onSendSuggestion: (String) -> Void

    private var hasVisibleSuggestions: Bool {
        guard !viewModel.suggestedResponses.isEmpty,
              viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty,
              viewModel.selectedFiles.isEmpty,
              viewModel.selectedImageData.isEmpty,
              viewModel.selectedSlashCommands.isEmpty,
              viewModel.selectedContextItems.isEmpty,
              !viewModel.isActivelyRunning,
              viewModel.pendingInteraction == nil,
              !viewModel.canProceed,
              !viewModel.isLatestMessageError,
              !viewModel.showMentionPicker else {
            return false
        }
        return viewModel.suggestedResponses.contains { text in
            !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                && text != viewModel.dismissedPredictedSuggestion
        }
    }

    var body: some View {
        if viewModel.isLatestMessageError || viewModel.canProceed || hasVisibleSuggestions {
            ScrollView(.horizontal, showsIndicators: false) {
                HStack(alignment: .top, spacing: 8) {
                    if viewModel.isLatestMessageError {
                        Button(action: onContinue) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text(String(localized: "继续"))
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(Capsule())
                            .shadow(color: Color.blue.opacity(0.32), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        .contextMenu {
                            Button {
                                onInsertContinue()
                            } label: {
                                Label("填入输入框", systemImage: "square.and.pencil")
                            }
                        }
                        if AppSettings.shared.useFloatingComposer {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await viewModel.dismissCurrentAttention(kind: "error") }
                            } label: {
                                Text(String(localized: "忽略"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 11)
                                    .frame(height: 32)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule().stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    if viewModel.canProceed {
                        Button(action: onProceed) {
                            HStack(spacing: 6) {
                                Image(systemName: "play.fill")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundColor(.white)
                                Text(String(localized: "继续执行"))
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundColor(.white)
                            }
                            .padding(.horizontal, 14)
                            .frame(height: 32)
                            .background(Color.blue)
                            .clipShape(Capsule())
                            .shadow(color: Color.blue.opacity(0.32), radius: 4, x: 0, y: 2)
                        }
                        .buttonStyle(.plain)
                        if AppSettings.shared.useFloatingComposer {
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                Task { await viewModel.dismissCurrentAttention(kind: "proceed") }
                            } label: {
                                Text(String(localized: "忽略"))
                                    .font(.system(size: 12.5, weight: .medium))
                                    .foregroundColor(.secondary)
                                    .padding(.horizontal, 11)
                                    .frame(height: 32)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(Capsule())
                                    .overlay(
                                        Capsule().stroke(Color.primary.opacity(0.10), lineWidth: 0.7)
                                    )
                            }
                            .buttonStyle(.plain)
                        }
                    }

                    ChatSuggestedReplyChipsHost(
                        viewModel: viewModel,
                        isInputFocused: $isInputFocused,
                        maxChipWidth: maxChipWidth,
                        onSendSuggestion: onSendSuggestion
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, 2)
            }
            .transition(.opacity.combined(with: .move(edge: .bottom)))
        }
    }
}

struct ChatComposerBottomTrailingCluster: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    var sendPickerState: SendSlidePickerState? = nil
    var expandedComposerState: ChatExpandedComposerState? = nil
    let isInputFocused: Bool
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void
    var onFinishAlwaysMicAutoSend: (() -> Void)? = nil
    var onCancelAlwaysMic: (() -> Void)? = nil
    var onShortTapAlwaysMicHint: (() -> Void)? = nil
    var onStartLockedAlwaysMic: (() -> Void)? = nil

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var showAlwaysVisibleMicButton: Bool {
        AppSettings.shared.isAlwaysVisibleMicEnabled && !voiceCall.isInCall
    }

    private var showInlineMicButton: Bool {
        let isHoldingInputBox = dictationManager.isDictating && dictationManager.triggerSource == .inputBox
        let isHoldingVoiceBtn = dictationManager.isDictating && dictationManager.triggerSource == .voiceButton
        return AppSettings.shared.isDictationEnabled
            && !AppSettings.shared.isWeChatHoldToTalkEnabled
            && !AppSettings.shared.isAlwaysVisibleMicEnabled
            && !voiceCall.isInCall
            && !isHoldingInputBox
            && !isHoldingVoiceBtn
            && (hasSendableDraft || isInputFocused || dictationManager.triggerSource == .inlineMic)
    }

    var body: some View {
        HStack(spacing: 8) {
            if showAlwaysVisibleMicButton {
                AlwaysVisibleMicHoldButton(
                    dictationManager: dictationManager,
                    diameter: 34,
                    onStartDictation: { onStartDictation(.alwaysMic, true) },
                    onFinishAutoSend: { onFinishAlwaysMicAutoSend?() },
                    onCancelDictation: { onCancelAlwaysMic?() },
                    onShortTapHint: { onShortTapAlwaysMicHint?() },
                    onAccessibilityStartLocked: { onStartLockedAlwaysMic?() }
                )
            } else if showInlineMicButton {
                InlineMicDictationButton(
                    dictationManager: dictationManager,
                    onStartDictation: onStartDictation
                )
            }

            ChatComposerActionButton(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                sendPickerState: sendPickerState,
                compact: true,
                hasSendableDraft: hasSendableDraft,
                isSendDisabled: isSendDisabled,
                isKeyboardShortcutActive: !(expandedComposerState?.isExpanded ?? false),
                onSend: onSend,
                onAlternateSend: onAlternateSend,
                onSelectSlideAction: onSelectSlideAction,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
        .animation(.easeInOut(duration: 0.18), value: hasSendableDraft)
        .animation(.easeInOut(duration: 0.18), value: isInputFocused)
        .animation(.easeInOut(duration: 0.2), value: viewModel.isActivelyRunning)
        .animation(.easeInOut(duration: 0.2), value: voiceCall.isInCall)
    }
}

enum ChatComposerTypingDetector {
    @MainActor
    static func handleTextChange(
        oldText: String,
        newText: String,
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Binding<Bool>
    ) {
        let len = (newText as NSString).length
        let cursor = viewModel.inputSelectionUTF16.length == 0
            ? max(0, min(viewModel.inputSelectionUTF16.location, len))
            : len
        let newMatch = SlashCommandFilter.match(in: newText, cursorUTF16Offset: cursor)
        if newMatch == nil {
            isSlashPickerDismissed.wrappedValue = false
        } else if let m = newMatch, m.query.isEmpty, newText.count > oldText.count {
            // Newly typed "/" anywhere (start, middle, or end) always re-opens picker
            isSlashPickerDismissed.wrappedValue = false
        }
        detectAtMentionTyping(oldText: oldText, newText: newText, cursorUTF16Offset: cursor, viewModel: viewModel)
    }

    @MainActor
    static func handleSelectionChange(
        newSelection: NSRange,
        viewModel: ChatViewModel,
        isSlashPickerDismissed: Binding<Bool>
    ) {
        guard !viewModel.isInputMarkedTextActive else { return }
        guard newSelection.length == 0 else {
            isSlashPickerDismissed.wrappedValue = false
            if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
                viewModel.closeMentionPicker(userDismissed: false)
            }
            return
        }
        if SlashCommandFilter.match(in: viewModel.inputText, cursorUTF16Offset: newSelection.location) == nil {
            isSlashPickerDismissed.wrappedValue = false
        }
        detectAtMentionTyping(oldText: viewModel.inputText, newText: viewModel.inputText, cursorUTF16Offset: newSelection.location, viewModel: viewModel)
    }

    @MainActor
    static func detectAtMentionTyping(
        oldText: String,
        newText: String,
        cursorUTF16Offset: Int,
        viewModel: ChatViewModel
    ) {
        guard !viewModel.isInputMarkedTextActive else { return }
        if let query = SlashCommandFilter.atMentionQuery(of: newText, cursorUTF16Offset: cursorUTF16Offset) {
            if query.isEmpty && newText.count > oldText.count {
                // 刚敲出新的 "@" 时解除之前针对旧片段的关闭静音
                viewModel.isMentionPickerDismissedForCurrentAt = false
            }
            if viewModel.isMentionPickerDismissedForCurrentAt {
                return
            }
            if !viewModel.showMentionPicker {
                viewModel.openMentionPicker(query: query, manual: false)
            } else if !viewModel.isMentionPickerManual {
                viewModel.scheduleMentionSearch(query: query)
            }
            return
        }
        viewModel.isMentionPickerDismissedForCurrentAt = false
        if viewModel.showMentionPicker && !viewModel.isMentionPickerManual {
            viewModel.closeMentionPicker(userDismissed: false)
        }
    }
}

/// 经典底部输入栏的胶囊输入框与右侧 44×44 发送/停止/语音主按钮行。
/// 独立为子 View 以隔离 viewModel.inputText 的 @Observable 订阅，避免打字时重绘整个 ChatView.body。
struct ChatClassicInputTextAndSendRow: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    var sendPickerState: SendSlidePickerState? = nil
    let expandedComposerState: ChatExpandedComposerState
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let bottomPadding: CGFloat
    let onExpandComposer: () -> Void
    var onSelectWorkflow: (() -> Void)? = nil
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void
    var onFinishAlwaysMicAutoSend: (() -> Void)? = nil
    var onCancelAlwaysMic: (() -> Void)? = nil
    var onShortTapAlwaysMicHint: (() -> Void)? = nil
    var onStartLockedAlwaysMic: (() -> Void)? = nil

    @State private var isHoldingInputBoxLocal = false
    @State private var hasAtLeastThreeVisualLines = false
    @State private var suppressDraftTextBox = false
    @State private var stayInTextEditor = false
    @State private var settings = AppSettings.shared

    private var isWeChatFeatureEnabled: Bool {
        settings.isWeChatHoldToTalkEnabled
    }

    private var isWeChatVoiceBarVisible: Bool {
        guard isWeChatFeatureEnabled, !voiceCall.isInCall, settings.wechatVoiceBarActive else { return false }
        if dictationManager.isDictating && dictationManager.triggerSource == .inputBox {
            return true
        }
        if settings.dictationHoldToTalkAutoSend && dictationManager.isFinalizing {
            return true
        }
        if suppressDraftTextBox {
            return true
        }
        if stayInTextEditor {
            return false
        }
        if !settings.dictationHoldToTalkAutoSend && dictationManager.isFinalizing {
            return false
        }
        return viewModel.inputText.isEmpty
    }

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var hasAtLeastThreeExplicitLines: Bool {
        var newlineCount = 0
        for scalar in viewModel.inputText.unicodeScalars where scalar.value == 10 {
            newlineCount += 1
            if newlineCount >= 2 { return true }
        }
        return false
    }

    /// 仅当输入内容实际达到 3 行及以上（含 ≥2 个换行或自动折满 3 行）时才在输入框右上角露出全屏展开按钮，
    /// 为右下角麦克风按钮留足垂直间距，避免 2 行时上下两按钮贴紧重叠。
    private var shouldShowInlineExpandButton: Bool {
        !viewModel.inputText.isEmpty && (hasAtLeastThreeVisualLines || hasAtLeastThreeExplicitLines)
    }

    private var isHoldVoiceReady: Bool {
        false
    }

    private var isHoldingInputBox: Bool {
        isHoldingInputBoxLocal || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
    }

    private var showAlwaysVisibleMicButton: Bool {
        settings.isAlwaysVisibleMicEnabled && !voiceCall.isInCall
    }

    private var showInlineMicButton: Bool {
        settings.isDictationEnabled
            && !isWeChatFeatureEnabled
            && !showAlwaysVisibleMicButton
            && !voiceCall.isInCall
            && !isHoldingInputBox
            && (isInputFocused || !viewModel.inputText.isEmpty || dictationManager.triggerSource == .inlineMic)
    }

    private var placeholderText: String {
        if isHoldVoiceReady {
            return String(localized: "可按住 转文字")
        }
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "发送对 Agent 的指令...")
    }

    private var capsuleFillColor: Color {
        if isHoldingInputBox {
            return dictationManager.isCancellingHold
                ? Color.red.opacity(0.12)
                : Color.indigo.opacity(0.11)
        }
        return Color(uiColor: .secondarySystemBackground)
    }

    private var capsuleStrokeColor: Color {
        if isHoldingInputBox {
            return dictationManager.isCancellingHold
                ? Color.red.opacity(0.50)
                : Color.indigo.opacity(0.42)
        }
        return Color.primary.opacity(0.06)
    }

    var body: some View {
        HStack(alignment: .bottom, spacing: isWeChatFeatureEnabled ? 8 : 10) {
            if isWeChatFeatureEnabled {
                WeChatVoiceToggleButton(
                    isVoiceBarActive: isWeChatVoiceBarVisible,
                    size: 38,
                    isDisabled: voiceCall.isInCall,
                    onToggle: {
                        guard !voiceCall.isInCall else { return }
                        if isWeChatVoiceBarVisible {
                            suppressDraftTextBox = false
                            stayInTextEditor = false
                            settings.wechatVoiceBarActive = false
                            isInputFocused = true
                        } else {
                            isInputFocused = false
                            UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                            stayInTextEditor = false
                            settings.wechatVoiceBarActive = true
                            suppressDraftTextBox = !viewModel.inputText.isEmpty
                        }
                    }
                )
                .padding(.bottom, 3)
            }

            ZStack {
                ZStack(alignment: .topTrailing) {
                    BracketPlaceholderUITextView(
                        text: $viewModel.inputText,
                        placeholder: placeholderText,
                        placeholderAlignment: isHoldVoiceReady ? .center : .natural,
                        isFocused: $isInputFocused,
                        pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                        pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                        selectionUTF16: $viewModel.inputSelectionUTF16,
                        isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                        pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                        isExpanded: false,
                        isActiveHost: !expandedComposerState.isExpandedHostActive,
                        isHiddenInComposer: isWeChatVoiceBarVisible,
                        isHoldToDictateIntercepting: isHoldVoiceReady || isHoldingInputBox,
                        maxCollapsedLines: 5,
                        fontSize: 16,
                        textContainerInset: UIEdgeInsets(
                            top: 11,
                            left: 14,
                            bottom: 11,
                            right: (shouldShowInlineExpandButton || showInlineMicButton || showAlwaysVisibleMicButton) ? 40 : 14
                        ),
                        visualLineThreshold: 3,
                        onVisualLineThresholdChanged: { meets in
                            if hasAtLeastThreeVisualLines != meets {
                                hasAtLeastThreeVisualLines = meets
                            }
                        },
                        onPasteImages: onPasteImages,
                        isPickerKeyboardNavActive: {
                            !expandedComposerState.isExpandedHostActive
                                && ChatComposerHardwareKeyHandler.isPickerActive(
                                    viewModel: viewModel,
                                    isSlashPickerDismissed: isSlashPickerDismissed
                                )
                        },
                        onHardwareKeyEvent: { event in
                            guard !expandedComposerState.isExpandedHostActive else { return false }
                            return ChatComposerHardwareKeyHandler.handle(
                                event: event,
                                viewModel: viewModel,
                                isSlashPickerDismissed: $isSlashPickerDismissed,
                                onSelectWorkflow: onSelectWorkflow,
                                onSend: {
                                    stayInTextEditor = false
                                    suppressDraftTextBox = false
                                    onSend()
                                },
                                onAlternateSend: onAlternateSend.map { alt in
                                    {
                                        stayInTextEditor = false
                                        suppressDraftTextBox = false
                                        alt()
                                    }
                                }
                            )
                        }
                    )
                    .frame(maxWidth: .infinity)
                    .overlay {
                        if isHoldVoiceReady || isHoldingInputBox {
                            HoldToDictateInputOverlay(
                                dictationManager: dictationManager,
                                isHoldingLocal: $isHoldingInputBoxLocal,
                                onTapFocus: { isInputFocused = true },
                                onStartDictation: {
                                    isInputFocused = false
                                    onStartDictation(.inputBox, true)
                                }
                            )
                        }
                    }
                    .overlay(alignment: .bottomTrailing) {
                        if showAlwaysVisibleMicButton {
                            AlwaysVisibleMicHoldButton(
                                dictationManager: dictationManager,
                                diameter: 30,
                                onStartDictation: {
                                    isInputFocused = false
                                    onStartDictation(.alwaysMic, true)
                                },
                                onFinishAutoSend: { onFinishAlwaysMicAutoSend?() },
                                onCancelDictation: { onCancelAlwaysMic?() },
                                onShortTapHint: { onShortTapAlwaysMicHint?() },
                                onAccessibilityStartLocked: { onStartLockedAlwaysMic?() }
                            )
                            .padding(.bottom, 7)
                            .padding(.trailing, 7)
                        } else if showInlineMicButton {
                            InlineMicDictationButton(
                                dictationManager: dictationManager,
                                onStartDictation: onStartDictation
                            )
                            .padding(.bottom, 7)
                            .padding(.trailing, 7)
                            .transition(.opacity.combined(with: .scale(scale: 0.85)))
                        }
                    }

                    if shouldShowInlineExpandButton && !isWeChatVoiceBarVisible {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onExpandComposer()
                        } label: {
                            Image(systemName: "arrow.up.left.and.arrow.down.right")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundColor(.secondary)
                                .frame(width: 24, height: 24)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.8), in: Circle())
                                .contentShape(Circle())
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 7)
                        .padding(.trailing, 7)
                        .transition(.opacity.combined(with: .scale(scale: 0.85)))
                        .accessibilityLabel(String(localized: "展开全屏编辑"))
                    }
                }
                .frame(minHeight: 44, maxHeight: isWeChatVoiceBarVisible ? 44 : nil)
                .background(capsuleFillColor)
                .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
                .overlay(
                    RoundedRectangle(cornerRadius: 22, style: .continuous)
                        .stroke(capsuleStrokeColor, lineWidth: isHoldingInputBox ? 1.2 : 0.8)
                )
                .allowsHitTesting(!isWeChatVoiceBarVisible)
                .accessibilityHidden(isWeChatVoiceBarVisible)
                .animation(.easeOut(duration: 0.16), value: shouldShowInlineExpandButton)
                .animation(.easeOut(duration: 0.16), value: showInlineMicButton)
                .animation(.easeOut(duration: 0.16), value: isHoldingInputBox)
                .animation(.easeOut(duration: 0.14), value: dictationManager.isCancellingHold)

                if isWeChatFeatureEnabled {
                    WeChatHoldToTalkBar(
                        dictationManager: dictationManager,
                        autoSendOnRelease: settings.dictationHoldToTalkAutoSend,
                        barHeight: 44,
                        cornerRadius: 22,
                        isVisible: isWeChatVoiceBarVisible,
                        onStartDictation: {
                            isInputFocused = false
                            onStartDictation(.inputBox, true)
                        },
                        onFinishDictation: { cancelled in
                            if cancelled {
                                dictationManager.cancel()
                            } else if settings.dictationHoldToTalkAutoSend {
                                Task {
                                    let result = await dictationManager.stopAndFlushResult(timeoutSeconds: 15.0)
                                    let trimmed = result.text.trimmingCharacters(in: .whitespacesAndNewlines)
                                    if result.canAutoSend {
                                        viewModel.inputText = trimmed
                                        suppressDraftTextBox = false
                                        stayInTextEditor = false
                                        onSend()
                                    } else if !trimmed.isEmpty {
                                        suppressDraftTextBox = false
                                        stayInTextEditor = true
                                    }
                                }
                            } else {
                                suppressDraftTextBox = false
                                stayInTextEditor = true
                                dictationManager.stop()
                            }
                        }
                    )
                }
            }
            .frame(maxWidth: .infinity)

            ChatComposerActionButton(
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                sendPickerState: sendPickerState,
                compact: false,
                hasSendableDraft: hasSendableDraft,
                isSendDisabled: isSendDisabled,
                isKeyboardShortcutActive: !expandedComposerState.isExpanded,
                onSend: {
                    stayInTextEditor = false
                    suppressDraftTextBox = false
                    onSend()
                },
                onAlternateSend: onAlternateSend.map { alt in
                    {
                        stayInTextEditor = false
                        suppressDraftTextBox = false
                        alt()
                    }
                },
                onSelectSlideAction: onSelectSlideAction.map { handler in
                    { action in
                        if action != .schedule {
                            stayInTextEditor = false
                            suppressDraftTextBox = false
                        }
                        handler(action)
                    }
                },
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
        .padding(.horizontal, 16)
        .padding(.bottom, bottomPadding)
        .animation(.easeInOut(duration: 0.2), value: viewModel.isActivelyRunning)
        .animation(.easeInOut(duration: 0.2), value: voiceCall.isInCall)
        .animation(.easeInOut(duration: 0.18), value: hasSendableDraft)
        .onChange(of: viewModel.isSending) { _, sending in
            if sending {
                stayInTextEditor = false
                suppressDraftTextBox = false
            }
        }
        .onChange(of: viewModel.inputText) { oldText, newText in
            if newText.isEmpty {
                if hasAtLeastThreeVisualLines {
                    hasAtLeastThreeVisualLines = false
                }
                if suppressDraftTextBox {
                    suppressDraftTextBox = false
                }
            }
            ChatComposerTypingDetector.handleTextChange(
                oldText: oldText,
                newText: newText,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
        .onChange(of: viewModel.inputSelectionUTF16) { _, newSelection in
            ChatComposerTypingDetector.handleSelectionChange(
                newSelection: newSelection,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
    }
}

/// 悬浮 24pt 圆角输入框内的无边框多行文本区域（发送与语音按钮位于其下方的集成底栏）。
struct ChatFloatingInputTextRow: View {
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    let expandedComposerState: ChatExpandedComposerState
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    var hasTopAttachments: Bool = false
    let onExpandComposer: () -> Void
    var onSelectWorkflow: (() -> Void)? = nil
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var isHoldingInputBoxLocal = false
    @State private var suppressDraftTextBox = false
    @State private var stayInTextEditor = false
    @State private var settings = AppSettings.shared

    private var isWeChatFeatureEnabled: Bool {
        settings.isWeChatHoldToTalkEnabled
    }

    private var isWeChatVoiceBarVisible: Bool {
        guard isWeChatFeatureEnabled, !voiceCall.isInCall, settings.wechatVoiceBarActive else { return false }
        if dictationManager.isDictating && dictationManager.triggerSource == .inputBox {
            return true
        }
        if settings.dictationHoldToTalkAutoSend && dictationManager.isFinalizing {
            return true
        }
        if suppressDraftTextBox {
            return true
        }
        if stayInTextEditor {
            return false
        }
        if !settings.dictationHoldToTalkAutoSend && dictationManager.isFinalizing {
            return false
        }
        return viewModel.inputText.isEmpty
    }

    private var isHoldVoiceReady: Bool {
        false
    }

    private var isHoldingInputBox: Bool {
        isHoldingInputBoxLocal || (dictationManager.isDictating && dictationManager.triggerSource == .inputBox)
    }

    /// 仅当输入内容超过约 4 行（较长多行草稿）时才在文本区右上角露出全屏展开按钮，且置于独立安全内边距中永不裁切。
    private var shouldShowInlineExpandButton: Bool {
        let text = viewModel.inputText
        guard !text.isEmpty else { return false }
        let explicitLines = text.reduce(into: 1) { count, ch in
            if ch == "\n" { count += 1 }
        }
        if explicitLines >= 5 {
            return true
        }
        var visualUnits = 0
        for scalar in text.unicodeScalars {
            if scalar.value == 10 {
                visualUnits = ((visualUnits / 38) + 1) * 38
            } else {
                visualUnits += scalar.value > 0x2E7F ? 2 : 1
            }
        }
        return visualUnits >= 156
    }

    private var placeholderText: String {
        if isHoldVoiceReady {
            return String(localized: "可按住 转文字")
        }
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "发送对 Agent 的指令...")
    }

    var body: some View {
        HStack(alignment: .bottom, spacing: isWeChatFeatureEnabled ? (isWeChatVoiceBarVisible ? 8 : 4) : 0) {
            if isWeChatFeatureEnabled {
                WeChatVoiceToggleButton(
                    isVoiceBarActive: isWeChatVoiceBarVisible,
                    size: 34,
                    isDisabled: voiceCall.isInCall,
                    onToggle: {
                        guard !voiceCall.isInCall else { return }
                        if isWeChatVoiceBarVisible {
                            suppressDraftTextBox = false
                            stayInTextEditor = false
                            settings.wechatVoiceBarActive = false
                            isInputFocused = true
                        } else {
                            isInputFocused = false
                            UIApplication.shared.sendAction(#selector(UIResponder.resignFirstResponder), to: nil, from: nil, for: nil)
                            stayInTextEditor = false
                            settings.wechatVoiceBarActive = true
                            suppressDraftTextBox = !viewModel.inputText.isEmpty
                        }
                    }
                )
                .padding(.leading, 10)
                .padding(.bottom, isWeChatVoiceBarVisible ? 9 : 5)
            }

            ZStack(alignment: .bottom) {
                ZStack(alignment: .topTrailing) {
                    BracketPlaceholderUITextView(
                        text: $viewModel.inputText,
                        placeholder: placeholderText,
                        placeholderAlignment: isHoldVoiceReady ? .center : .natural,
                        isFocused: $isInputFocused,
                        pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                        pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                        selectionUTF16: $viewModel.inputSelectionUTF16,
                        isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                        pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                        isExpanded: false,
                        isActiveHost: !expandedComposerState.isExpandedHostActive,
                        isHiddenInComposer: isWeChatVoiceBarVisible,
                        isHoldToDictateIntercepting: isHoldVoiceReady || isHoldingInputBox,
                        maxCollapsedLines: hasTopAttachments ? 4 : 5,
                        fontSize: 16,
                        textContainerInset: UIEdgeInsets(
                            top: hasTopAttachments ? 8 : 11,
                            left: 14,
                            bottom: 8,
                            right: shouldShowInlineExpandButton ? 42 : 14
                        ),
                        onPasteImages: onPasteImages,
                        isPickerKeyboardNavActive: {
                            !expandedComposerState.isExpandedHostActive
                                && ChatComposerHardwareKeyHandler.isPickerActive(
                                    viewModel: viewModel,
                                    isSlashPickerDismissed: isSlashPickerDismissed
                                )
                        },
                        onHardwareKeyEvent: { event in
                            guard !expandedComposerState.isExpandedHostActive else { return false }
                            return ChatComposerHardwareKeyHandler.handle(
                                event: event,
                                viewModel: viewModel,
                                isSlashPickerDismissed: $isSlashPickerDismissed,
                                onSelectWorkflow: onSelectWorkflow,
                                onSend: {
                                    stayInTextEditor = false
                                    suppressDraftTextBox = false
                                    onSend()
                                },
                                onAlternateSend: onAlternateSend.map { alt in
                                    {
                                        stayInTextEditor = false
                                        suppressDraftTextBox = false
                                        alt()
                                    }
                                }
                            )
                        }
                    )
                    .frame(maxWidth: .infinity)
                    .clipped()
                    .overlay {
                        if isHoldVoiceReady || isHoldingInputBox {
                            HoldToDictateInputOverlay(
                                dictationManager: dictationManager,
                                isHoldingLocal: $isHoldingInputBoxLocal,
                                onTapFocus: { isInputFocused = true },
                                onStartDictation: {
                                    isInputFocused = false
                                    onStartDictation(.inputBox, true)
                                }
                            )
                        }
                    }

                    if shouldShowInlineExpandButton && !isWeChatVoiceBarVisible {
                        Button {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            onExpandComposer()
                        } label: {
                            Image(systemName: "arrow.up.left.and.arrow.down.right")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 28, height: 28)
                                .background(Color.primary.opacity(0.07), in: Circle())
                                .contentShape(Circle())
                        }
                        .buttonStyle(.plain)
                        .padding(.top, 8)
                        .padding(.trailing, 10)
                        .transition(.opacity.combined(with: .scale(scale: 0.86)))
                        .accessibilityLabel(String(localized: "展开全屏编辑"))
                    }
                }
                .frame(minHeight: 40, maxHeight: isWeChatVoiceBarVisible ? 40 : nil)
                .clipped()
                .background(
                    isHoldingInputBox
                        ? (dictationManager.isCancellingHold ? Color.red.opacity(0.10) : Color.indigo.opacity(0.08))
                        : Color.clear
                )
                .allowsHitTesting(!isWeChatVoiceBarVisible)
                .accessibilityHidden(isWeChatVoiceBarVisible)

                if isWeChatFeatureEnabled {
                    WeChatHoldToTalkBar(
                        dictationManager: dictationManager,
                        autoSendOnRelease: settings.dictationHoldToTalkAutoSend,
                        barHeight: 40,
                        cornerRadius: 20,
                        isVisible: isWeChatVoiceBarVisible,
                        onStartDictation: {
                            isInputFocused = false
                            onStartDictation(.inputBox, true)
                        },
                        onFinishDictation: { cancelled in
                            if cancelled {
                                dictationManager.cancel()
                            } else if settings.dictationHoldToTalkAutoSend {
                                Task {
                                    let result = await dictationManager.stopAndFlushResult(timeoutSeconds: 15.0)
                                    let trimmed = result.text.trimmingCharacters(in: .whitespacesAndNewlines)
                                    if result.canAutoSend {
                                        viewModel.inputText = trimmed
                                        suppressDraftTextBox = false
                                        stayInTextEditor = false
                                        onSend()
                                    } else if !trimmed.isEmpty {
                                        suppressDraftTextBox = false
                                        stayInTextEditor = true
                                    }
                                }
                            } else {
                                suppressDraftTextBox = false
                                stayInTextEditor = true
                                dictationManager.stop()
                            }
                        }
                    )
                    .padding(.trailing, 10)
                    .padding(.top, isWeChatVoiceBarVisible ? (hasTopAttachments ? 6 : 9) : 0)
                    .padding(.bottom, isWeChatVoiceBarVisible ? 6 : 0)
                }
            }
            .frame(maxWidth: .infinity)
        }
        .animation(.easeOut(duration: 0.16), value: shouldShowInlineExpandButton)
        .animation(.easeOut(duration: 0.16), value: isHoldingInputBox)
        .animation(.easeOut(duration: 0.14), value: dictationManager.isCancellingHold)
        .onChange(of: viewModel.isSending) { _, sending in
            if sending {
                stayInTextEditor = false
                suppressDraftTextBox = false
            }
        }
        .onChange(of: viewModel.inputText) { oldText, newText in
            if newText.isEmpty && suppressDraftTextBox {
                suppressDraftTextBox = false
            }
            ChatComposerTypingDetector.handleTextChange(
                oldText: oldText,
                newText: newText,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
        .onChange(of: viewModel.inputSelectionUTF16) { _, newSelection in
            ChatComposerTypingDetector.handleSelectionChange(
                newSelection: newSelection,
                viewModel: viewModel,
                isSlashPickerDismissed: $isSlashPickerDismissed
            )
        }
    }
}

/// 独立隔离在子视图中的全屏浮层附件栏：只订阅附件数组，不订阅 inputText，打字绝不触发主线程图片解码。
struct ChatExpandedAttachmentStrip: View {
    @Bindable var viewModel: ChatViewModel
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void

    private var hasAnyAttachment: Bool {
        !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    var body: some View {
        if hasAnyAttachment {
            let videoFiles = viewModel.selectedFiles.filter(\.isVideo)
            let docFiles = viewModel.selectedFiles.filter { !$0.isVideo }
            VStack(alignment: .leading, spacing: 6) {
                if !viewModel.selectedImageData.isEmpty || !videoFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(Array(viewModel.selectedImageData.enumerated()), id: \.offset) { index, data in
                                if let uiImage = DraftImageThumbnailCache.shared.thumbnail(for: data, maxPixelSize: 162) {
                                    ZStack(alignment: .topTrailing) {
                                        Button {
                                            onPreviewImageAt(index)
                                        } label: {
                                            Image(uiImage: uiImage)
                                                .resizable()
                                                .scaledToFill()
                                                .frame(width: 54, height: 54)
                                                .clipShape(RoundedRectangle(cornerRadius: 11, style: .continuous))
                                                .overlay(
                                                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                                                        .stroke(Color.primary.opacity(0.16), lineWidth: 0.8)
                                                )
                                        }
                                        .buttonStyle(.plain)

                                        Button {
                                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                            onRemoveImageAt(index)
                                        } label: {
                                            ZStack {
                                                Circle()
                                                    .fill(Color.black.opacity(0.68))
                                                    .frame(width: 19, height: 19)
                                                Image(systemName: "xmark")
                                                    .font(.system(size: 9, weight: .bold))
                                                    .foregroundColor(.white)
                                            }
                                        }
                                        .buttonStyle(.plain)
                                        .padding(3.5)
                                        .accessibilityLabel(String(localized: "移除图片"))
                                    }
                                }
                            }

                            ForEach(videoFiles) { videoFile in
                                DraftVideoThumbnailTile(
                                    file: videoFile,
                                    draftKey: viewModel.draftKey,
                                    size: 54,
                                    cornerRadius: 11,
                                    onPreview: onPreviewVideo,
                                    onRemove: { viewModel.removeFile(videoFile.id) },
                                    onRetry: { viewModel.retryFileUpload(videoFile.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !docFiles.isEmpty {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 6) {
                            ForEach(docFiles) { file in
                                DraftFileChipView(
                                    file: file,
                                    onRemove: { viewModel.removeFile(file.id) },
                                    onRetry: { viewModel.retryFileUpload(file.id) }
                                )
                            }
                        }
                        .padding(.horizontal, 16)
                    }
                }

                if !viewModel.selectedContextItems.isEmpty {
                    ContextMentionsChipBar(
                        items: viewModel.selectedContextItems,
                        horizontalPadding: 16,
                        onRemove: { id in viewModel.removeContextItem(id: id) }
                    )
                    .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.top, 8)
            .padding(.bottom, 6)

            Divider().opacity(0.25)
        }
    }
}

/// 独立宿主视图：只有此处订阅 `expandedState.isMounted`，展开/收起时不触发 `ChatView.body` 重绘。
struct ChatExpandedComposerOverlayHost: View {
    let expandedState: ChatExpandedComposerState
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    var sendPickerState: SendSlidePickerState? = nil
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let isRegularWidth: Bool
    let bottomPadding: CGFloat
    let chatAreaHeight: CGFloat
    let onSelectWorkflow: () -> Void
    let onOpenAttachmentSheet: () -> Void
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    var body: some View {
        if expandedState.isMounted {
            ChatExpandedComposerOverlay(
                expandedState: expandedState,
                viewModel: viewModel,
                voiceCall: voiceCall,
                dictationManager: dictationManager,
                sendPickerState: sendPickerState,
                isInputFocused: $isInputFocused,
                isSlashPickerDismissed: $isSlashPickerDismissed,
                isRegularWidth: isRegularWidth,
                bottomPadding: bottomPadding,
                chatAreaHeight: chatAreaHeight,
                onSelectWorkflow: onSelectWorkflow,
                onOpenAttachmentSheet: onOpenAttachmentSheet,
                onPreviewImageAt: onPreviewImageAt,
                onPreviewVideo: onPreviewVideo,
                onRemoveImageAt: onRemoveImageAt,
                onPasteImages: onPasteImages,
                onSend: onSend,
                onAlternateSend: onAlternateSend,
                onSelectSlideAction: onSelectSlideAction,
                onCancel: onCancel,
                onStartVoiceCall: onStartVoiceCall,
                onStartDictation: onStartDictation
            )
        }
    }
}

/// 非破坏性全屏长文编辑浮层（叠加在对话上方，完整保留对话滚动位置、审批卡与所有 Sheet 宿主，支持全屏模型筛选切换）
struct ChatExpandedComposerOverlay: View {
    @Environment(\.colorScheme) private var colorScheme
    let expandedState: ChatExpandedComposerState
    @Bindable var viewModel: ChatViewModel
    var voiceCall: VoiceCallManager
    let dictationManager: AudioDictationManager
    var sendPickerState: SendSlidePickerState? = nil
    @Binding var isInputFocused: Bool
    @Binding var isSlashPickerDismissed: Bool
    let isRegularWidth: Bool
    let bottomPadding: CGFloat
    let chatAreaHeight: CGFloat
    let onSelectWorkflow: () -> Void
    let onOpenAttachmentSheet: () -> Void
    let onPreviewImageAt: (Int) -> Void
    let onPreviewVideo: (DraftVideoPreviewItem) -> Void
    let onRemoveImageAt: (Int) -> Void
    var onPasteImages: (([UIImage]) -> Void)? = nil
    let onSend: () -> Void
    var onAlternateSend: (() -> Void)? = nil
    var onSelectSlideAction: ((SendSlideAction) -> Void)? = nil
    let onCancel: () -> Void
    let onStartVoiceCall: () -> Void
    let onStartDictation: (DictationTriggerSource, Bool) -> Void

    @State private var showModelFilterPanel: Bool = false
    @State private var selectedModelProviderFilter: String = "all"
    @State private var modelFilterQuery: String = ""
    @State private var overlayContainerHeight: CGFloat = 0

    private var hasSendableDraft: Bool {
        !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            || !viewModel.selectedImageData.isEmpty
            || !viewModel.selectedFiles.isEmpty
            || !viewModel.selectedSlashCommands.isEmpty
            || !viewModel.selectedContextItems.isEmpty
    }

    private var isSendDisabled: Bool {
        viewModel.isSending
            || viewModel.selectedFiles.contains(where: { !$0.isUploaded })
            || !hasSendableDraft
    }

    private var activeCursorUTF16Offset: Int? {
        let len = (viewModel.inputText as NSString).length
        guard viewModel.inputSelectionUTF16.length == 0 else { return nil }
        return max(0, min(viewModel.inputSelectionUTF16.location, len))
    }

    private var expandedPlaceholderText: String {
        if viewModel.selectedSlashCommands.contains(where: { $0.name.lowercased() == "btw" }) {
            return String(localized: "输入旁路提问（不打断主对话）...")
        }
        if viewModel.shouldQueueNewMessage {
            return String(localized: "向队列添加指令...")
        }
        return String(localized: "输入较长指令，支持 @ 引用上下文或 / 调用命令...")
    }

    private var hiddenSheetOffsetY: CGFloat {
        if overlayContainerHeight > 1 {
            return overlayContainerHeight
        }
        return max(chatAreaHeight + 120, 520)
    }

    var body: some View {
        let isPresented = expandedState.isVisualPresented
        let sheetShape = UnevenRoundedRectangle(
            topLeadingRadius: 20,
            bottomLeadingRadius: 0,
            bottomTrailingRadius: 0,
            topTrailingRadius: 20,
            style: .continuous
        )

        ZStack(alignment: .bottom) {
            // 纯单层遮罩淡入淡出，避免对整屏 ZStack 施加 .transition(.opacity) 引发离屏 Group Opacity 合成
            Color.black.opacity(isPresented ? 0.32 : 0)
                .ignoresSafeArea()
                .allowsHitTesting(isPresented)
                .onTapGesture {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    isInputFocused = false
                    showModelFilterPanel = false
                    expandedState.dismiss(animated: true)
                }

            VStack(spacing: 0) {
                // 顶部极简栏：标题 + 模型筛选胶囊 + 收起按钮
                HStack(spacing: 8) {
                    Text(String(localized: "长文本编辑"))
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.24, dampingFraction: 0.90)) {
                            showModelFilterPanel.toggle()
                        }
                    } label: {
                        let accent = viewModel.activeModelProviderKind.accentColor
                        HStack(spacing: 4) {
                            Text(viewModel.activeModelDisplayName)
                                .font(.system(size: 12, weight: .semibold))
                                .lineLimit(1)
                            Image(systemName: showModelFilterPanel ? "chevron.up" : "chevron.down")
                                .font(.system(size: 9.5, weight: .bold))
                        }
                        .foregroundStyle(accent)
                        .padding(.horizontal, 10)
                        .frame(height: 28)
                        .background(accent.opacity(0.13), in: Capsule())
                        .overlay(
                            Capsule()
                                .stroke(accent.opacity(0.32), lineWidth: 0.8)
                        )
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "切换与筛选模型"))

                    Spacer(minLength: 4)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        showModelFilterPanel = false
                        expandedState.dismiss(animated: true)
                    } label: {
                        HStack(spacing: 4) {
                            Image(systemName: "arrow.down.right.and.arrow.up.left")
                                .font(.system(size: 11, weight: .semibold))
                            Text(String(localized: "收起"))
                                .font(.system(size: 12.5, weight: .semibold))
                                .lineLimit(1)
                                .fixedSize(horizontal: true, vertical: false)
                        }
                        .foregroundColor(.indigo)
                        .padding(.horizontal, 10)
                        .frame(height: 28)
                        .background(Color.indigo.opacity(0.12), in: Capsule())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "收起全屏编辑"))
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 10)

                if showModelFilterPanel {
                    expandedModelFilterPanel
                        .transition(.opacity.combined(with: .move(edge: .top)))
                }

                Divider().opacity(0.35)

                DraftConflictBannerHost(viewModel: viewModel)
                    .padding(.top, 6)

                if dictationManager.isDictating {
                    DictationActiveBar(dictationManager: dictationManager)
                        .padding(.top, 6)
                }

                ChatExpandedAttachmentStrip(
                    viewModel: viewModel,
                    onPreviewImageAt: onPreviewImageAt,
                    onPreviewVideo: onPreviewVideo,
                    onRemoveImageAt: onRemoveImageAt
                )

                ZStack(alignment: .bottom) {
                    BracketPlaceholderUITextView(
                        text: $viewModel.inputText,
                        placeholder: expandedPlaceholderText,
                        isFocused: $isInputFocused,
                        pendingSelectFirstPlaceholder: $viewModel.pendingSelectFirstPlaceholder,
                        pendingPlaceholderSearchStartUTF16: $viewModel.pendingPlaceholderSearchStartUTF16,
                        selectionUTF16: $viewModel.inputSelectionUTF16,
                        isMarkedTextActive: $viewModel.isInputMarkedTextActive,
                        pendingCursorUTF16Offset: $viewModel.pendingCursorUTF16Offset,
                        isExpanded: true,
                        isActiveHost: expandedState.isExpandedHostActive,
                        fontSize: 16.5,
                        textContainerInset: UIEdgeInsets(top: 12, left: 16, bottom: 16, right: 16),
                        onDidBecomeFirstResponder: {
                            expandedState.claimExpandedHostImmediately()
                        },
                        onPasteImages: onPasteImages,
                        isPickerKeyboardNavActive: {
                            expandedState.isExpandedHostActive
                                && ChatComposerHardwareKeyHandler.isPickerActive(
                                    viewModel: viewModel,
                                    isSlashPickerDismissed: isSlashPickerDismissed
                                )
                        },
                        onHardwareKeyEvent: { event in
                            guard expandedState.isExpandedHostActive else { return false }
                            return ChatComposerHardwareKeyHandler.handle(
                                event: event,
                                viewModel: viewModel,
                                isSlashPickerDismissed: $isSlashPickerDismissed,
                                onSelectWorkflow: onSelectWorkflow,
                                onSend: onSend,
                                onAlternateSend: onAlternateSend
                            )
                        }
                    )
                    .frame(maxWidth: .infinity, maxHeight: .infinity)

                    VStack(spacing: 0) {
                        ChatFloatingSlashPopupHost(
                            viewModel: viewModel,
                            isSlashPickerDismissed: $isSlashPickerDismissed,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240),
                            onSelectWorkflow: onSelectWorkflow
                        )
                        ChatFloatingMentionPopupHost(
                            viewModel: viewModel,
                            currentViewportHeight: max(160, chatAreaHeight > 0 ? min(chatAreaHeight * 0.55, 300) : 240)
                        )
                    }
                    .padding(.horizontal, 4)
                    .padding(.bottom, 4)
                }

                Divider().opacity(0.3)

                // 克制的底栏：+ 附件 + @ 引用 + / 命令 + 字数 + 收起键盘 + 发送/停止按钮（375pt 小屏同样从容不挤）
                HStack(spacing: 8) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onOpenAttachmentSheet()
                    } label: {
                        Image(systemName: "plus")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(.primary)
                            .frame(width: 28, height: 28)
                            .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Circle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "添加附件"))

                    quickTriggerButton(symbol: "@", label: String(localized: "引用")) {
                        viewModel.isMentionPickerDismissedForCurrentAt = false
                        insertTriggerAtCursor("@")
                    }
                    quickTriggerButton(symbol: "/", label: String(localized: "命令")) {
                        isSlashPickerDismissed = false
                        insertTriggerAtCursor("/")
                    }

                    Spacer(minLength: 4)

                    if !viewModel.inputText.isEmpty {
                        Text(String(localized: "\(viewModel.inputText.count) 字", locale: AppUILanguage.westernDigitLocale))
                            .font(.system(size: 11.5).monospacedDigit())
                            .foregroundStyle(.secondary)
                            .fixedSize()
                    }

                    if isInputFocused {
                        Button {
                            isInputFocused = false
                        } label: {
                            Image(systemName: "keyboard.chevron.compact.down")
                                .font(.system(size: 12.5, weight: .semibold))
                                .foregroundStyle(.secondary)
                                .frame(width: 28, height: 28)
                                .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Circle())
                        }
                        .buttonStyle(.plain)
                        .accessibilityLabel(String(localized: "收起键盘"))
                    }

                    if (AppSettings.shared.isDictationEnabled || AppSettings.shared.enableVoiceMode) && !voiceCall.isInCall && (hasSendableDraft || isInputFocused || dictationManager.triggerSource == .inlineMic) {
                        InlineMicDictationButton(
                            dictationManager: dictationManager,
                            onStartDictation: onStartDictation
                        )
                    }

                    ChatComposerActionButton(
                        viewModel: viewModel,
                        voiceCall: voiceCall,
                        dictationManager: dictationManager,
                        sendPickerState: sendPickerState,
                        compact: true,
                        hasSendableDraft: hasSendableDraft,
                        isSendDisabled: isSendDisabled,
                        isKeyboardShortcutActive: expandedState.isVisualPresented,
                        onSend: onSend,
                        onAlternateSend: onAlternateSend,
                        onSelectSlideAction: onSelectSlideAction,
                        onCancel: onCancel,
                        onStartVoiceCall: onStartVoiceCall,
                        onStartDictation: onStartDictation
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 8)
                .padding(.bottom, max(bottomPadding, 10))
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .clipShape(sheetShape)
            // 仅对纯几何背景 Shape 投射阴影，彻底避免 CoreAnimation 对含 UITextView 的整屏复合 VStack 做逐帧离屏光栅化阴影计算
            .background {
                sheetShape
                    .fill(Color(uiColor: .systemBackground))
                    .shadow(color: Color.black.opacity(0.18), radius: 14, x: 0, y: -4)
            }
            .overlay {
                sheetShape
                    .stroke(Color.primary.opacity(0.08), lineWidth: 0.8)
                    .allowsHitTesting(false)
            }
            .readableChatWidth(isRegularWidth)
            .padding(.top, 12)
            .ignoresSafeArea(.container, edges: .bottom)
            .offset(y: isPresented ? 0 : hiddenSheetOffsetY)
            .allowsHitTesting(isPresented)
        }
        .onGeometryChange(for: CGFloat.self) { proxy in
            proxy.size.height.rounded()
        } action: { newHeight in
            if newHeight > 1, abs(overlayContainerHeight - newHeight) > 1 {
                overlayContainerHeight = newHeight
            }
        }
        .onChange(of: expandedState.isExpandedHostActive) { _, isActive in
            if isActive && !isInputFocused {
                isInputFocused = true
            }
        }
    }

    @ViewBuilder
    private var expandedModelFilterPanel: some View {
        let store = ModelCatalogStore.shared
        let allFamilies = store.modelFamilies
        let hasOrch = allFamilies.contains(where: { $0.provider.lowercased() == "orchestrator" })
        let filterTabs: [(id: String, title: String)] = {
            var tabs: [(String, String)] = [
                ("all", String(localized: "全部")),
                ("gemini", "Gemini"),
                ("claude", "Claude")
            ]
            if hasOrch {
                tabs.append(("orchestrator", "Orch"))
            }
            return tabs
        }()

        let query = modelFilterQuery.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let filteredFamilies = allFamilies.filter { family in
            let providerOK = selectedModelProviderFilter == "all" || family.provider.lowercased() == selectedModelProviderFilter
            guard providerOK else { return false }
            guard !query.isEmpty else { return true }
            if family.name.lowercased().contains(query) { return true }
            return family.variants.contains {
                $0.id.lowercased().contains(query) || $0.rawName.lowercased().contains(query)
            }
        }

        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(filterTabs, id: \.id) { tab in
                            let selected = selectedModelProviderFilter == tab.id
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                withAnimation(.snappy(duration: 0.2, extraBounce: 0)) {
                                    selectedModelProviderFilter = tab.id
                                }
                            } label: {
                                Text(tab.title)
                                    .font(.system(size: 11.5, weight: selected ? .semibold : .medium))
                                    .foregroundStyle(selected ? Color.white : Color.primary.opacity(0.78))
                                    .padding(.horizontal, 10)
                                    .padding(.vertical, 4.5)
                                    .background(selected ? Color.indigo : Color.primary.opacity(0.07), in: Capsule())
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }

                HStack(spacing: 4) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                    TextField(String(localized: "筛选模型"), text: $modelFilterQuery)
                        .font(.system(size: 12))
                        .textFieldStyle(.plain)
                        .autocorrectionDisabled()
                        .textInputAutocapitalization(.never)
                    if !modelFilterQuery.isEmpty {
                        Button {
                            modelFilterQuery = ""
                        } label: {
                            Image(systemName: "xmark.circle.fill")
                                .font(.system(size: 11))
                                .foregroundStyle(.secondary)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .padding(.horizontal, 8)
                .frame(width: 122, height: 27)
                .background(Color.primary.opacity(0.06), in: Capsule())
            }
            .padding(.horizontal, 14)

            ScrollView(.vertical, showsIndicators: true) {
                VStack(spacing: 6) {
                    ForEach(filteredFamilies) { family in
                        let isActiveFamily = family.variants.contains(where: { $0.id == viewModel.activeModel })
                        let effortPills = HStack(spacing: 5) {
                            ForEach(family.variantsTopToBottom) { variant in
                                let isSelected = variant.id == viewModel.activeModel
                                let pillLabel = Self.localizedVariantShortLabel(variant)
                                Button {
                                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                    withAnimation(.easeInOut(duration: 0.15)) {
                                        viewModel.selectModel(variant.id)
                                        showModelFilterPanel = false
                                    }
                                } label: {
                                    Text(pillLabel)
                                        .font(.system(size: 11.5, weight: isSelected ? .semibold : .medium))
                                        .foregroundStyle(isSelected ? Color.white : Color.secondary)
                                        .lineLimit(1)
                                        .fixedSize()
                                        .padding(.horizontal, 8.5)
                                        .padding(.vertical, 4)
                                        .background(
                                            isSelected ? Color.indigo : Color.primary.opacity(0.07),
                                            in: Capsule()
                                        )
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        HStack(spacing: 8) {
                            Text(family.name)
                                .font(.system(size: 13, weight: isActiveFamily ? .semibold : .medium))
                                .foregroundStyle(isActiveFamily ? Color.indigo : Color.primary)
                                .lineLimit(1)

                            Spacer(minLength: 4)

                            ViewThatFits(in: .horizontal) {
                                effortPills
                                ScrollView(.horizontal, showsIndicators: false) {
                                    effortPills
                                }
                                .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        .padding(.horizontal, 11)
                        .padding(.vertical, 7)
                        .background(
                            RoundedRectangle(cornerRadius: 11, style: .continuous)
                                .fill(Color.primary.opacity(isActiveFamily ? 0.07 : 0.035))
                        )
                    }
                }
                .padding(.horizontal, 14)
            }
            .frame(maxHeight: 176)
        }
        .padding(.vertical, 8)
        .background(Color(uiColor: .secondarySystemBackground).opacity(0.55))
    }

    private static func localizedVariantShortLabel(_ variant: ModelVariant) -> String {
        let lang = AppUILanguage.current
        if let rank = variant.effortRank {
            return rank.shortLabel
        }
        let raw = variant.label.trimmingCharacters(in: .whitespacesAndNewlines)
        if raw.isEmpty || raw.lowercased() == "default" {
            switch lang {
            case .zhHans: return "选择"
            case .zhHant: return "選擇"
            case .ja: return "選択"
            case .vi: return "Chọn"
            case .ko: return "선택"
            case .ptBR: return "Escolher"
            case .ru: return "Выбрать"
            case .es: return "Elegir"
            case .de: return "Wählen"
            case .fr: return "Choisir"
            case .id: return "Pilih"
            case .th: return "เลือก"
            case .it: return "Scegli"
            case .pl: return "Wybierz"
            case .ar: return "اختيار"
            case .uk: return "Вибрати"
            case .he: return "בחירה"
            case .ms: return "Pilih"
            case .tr: return "Seç"
            case .en: return "Select"
            }
        }
        if raw.lowercased() == "thinking" || raw.lowercased() == "think" {
            switch lang {
            case .zhHans, .zhHant, .ja: return "思考"
            case .vi: return "Suy luận"
            case .ko: return "추론"
            case .ptBR: return "Raciocínio"
            case .ru: return "Думать"
            case .es: return "Pensar"
            case .de: return "Denken"
            case .fr: return "Réflexion"
            case .id: return "Nalar"
            case .th: return "คิด"
            case .it: return "Ragiona"
            case .pl: return "Myśl"
            case .ar: return "تفكير"
            case .uk: return "Думати"
            case .he: return "חשיבה"
            case .ms: return "Fikir"
            case .tr: return "Düşün"
            case .en: return "Think"
            }
        }
        return raw
    }

    private func quickTriggerButton(symbol: String, label: String, action: @escaping () -> Void) -> some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            action()
        } label: {
            HStack(spacing: 3) {
                Text(symbol)
                    .font(.system(size: 12.5, weight: .semibold, design: .monospaced))
                    .foregroundStyle(.indigo)
                Text(label)
                    .font(.system(size: 11.5, weight: .medium))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .fixedSize(horizontal: true, vertical: false)
            }
            .padding(.horizontal, 9)
            .frame(height: 28)
            .background(Color(uiColor: .tertiarySystemFill).opacity(0.75), in: Capsule())
        }
        .buttonStyle(.plain)
    }

    private func insertTriggerAtCursor(_ symbol: String) {
        guard !viewModel.isInputMarkedTextActive else { return }
        let current = viewModel.inputText
        let cursorIdx = SlashCommandFilter.resolvedCursorIndex(in: current, utf16Offset: activeCursorUTF16Offset)
        let prefix = String(current[..<cursorIdx])
        let suffix = String(current[cursorIdx...])
        var toInsert = symbol
        if let prev = prefix.last {
            let needsBoundary: Bool
            if symbol == "@" {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "@" || prev == "." || prev == "_" || prev == "-"
            } else {
                needsBoundary = (prev.isASCII && (prev.isLetter || prev.isNumber))
                    || prev == "/" || prev == ":" || prev == "." || prev == "_" || prev == "-"
            }
            if needsBoundary {
                toInsert = " " + symbol
            }
        }
        let updated = prefix + toInsert + suffix
        let nextOffset = (prefix + toInsert).utf16.count
        viewModel.inputText = updated
        viewModel.inputSelectionUTF16 = NSRange(location: nextOffset, length: 0)
        viewModel.pendingCursorUTF16Offset = nextOffset
        if !isInputFocused {
            isInputFocused = true
        }
    }
}

