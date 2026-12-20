import SwiftUI

public struct ConfirmUndoSheet: View {
    @Bindable var viewModel: ChatViewModel
    @Environment(\.dismiss) private var dismiss
    @State private var viewingDiffFile: RevertPreviewFile? = nil
    @State private var editedPrompt: String = ""
    @State private var conversationOnly: Bool = false
    
    public init(viewModel: ChatViewModel) {
        self.viewModel = viewModel
    }

    private var originalPromptTrimmed: String {
        (viewModel.activeUndoMessage?.content ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var editedPromptTrimmed: String {
        editedPrompt.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var isEditedResend: Bool {
        guard viewModel.activeUndoMessage?.isUser == true else { return false }
        return !editedPromptTrimmed.isEmpty && editedPromptTrimmed != originalPromptTrimmed
    }
    
    public var body: some View {
        NavigationStack {
            VStack(spacing: 0) {
                ScrollView {
                    VStack(alignment: .leading, spacing: 16) {
                        // Warning & Explanation Banner
                        HStack(alignment: .top, spacing: 12) {
                            Image(systemName: "arrow.uturn.backward.circle.fill")
                                .font(.system(size: 24))
                                .foregroundColor(.orange)
                                .flipsForRightToLeftLayoutDirection(true)
                            
                            VStack(alignment: .leading, spacing: 4) {
                                Text("确定要撤回到该消息吗？")
                                    .font(.system(size: 16, weight: .bold))
                                    .foregroundColor(.primary)
                                
                                Text("撤回将删除此消息及后续的所有对话历史与代码修改。该句话将被放回输入框，方便您重新编辑。")
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                        .padding(14)
                        .background(Color.orange.opacity(0.1))
                        .clipShape(RoundedRectangle(cornerRadius: 14))
                        
                        // Undone message preview / inline editor
                        if let msg = viewModel.activeUndoMessage {
                            VStack(alignment: .leading, spacing: 6) {
                                HStack {
                                    Text(msg.isUser ? String(localized: "原提问内容（可直接编辑并重发）") : String(localized: "撤回的内容："))
                                        .font(.system(size: 12, weight: .semibold))
                                        .foregroundColor(.secondary)
                                    Spacer()
                                    if isEditedResend {
                                        Text("已修改")
                                            .font(.system(size: 11, weight: .semibold))
                                            .foregroundColor(.blue)
                                    }
                                }
                                
                                if msg.isUser {
                                    TextField(
                                        String(localized: "修改后将撤回此轮并直接重发；不改则撤回至输入框"),
                                        text: $editedPrompt,
                                        axis: .vertical
                                    )
                                    .font(.system(size: 14))
                                    .foregroundColor(.primary)
                                    .lineLimit(2...6)
                                    .padding(12)
                                    .frame(maxWidth: .infinity, alignment: .leading)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 10))
                                    .overlay(
                                        RoundedRectangle(cornerRadius: 10)
                                            .stroke(isEditedResend ? Color.blue.opacity(0.45) : Color.primary.opacity(0.08), lineWidth: 0.8)
                                    )
                                } else {
                                    Text(msg.content.isEmpty ? String(localized: "（图片消息）") : msg.content)
                                        .font(.system(size: 14))
                                        .foregroundColor(.primary)
                                        .padding(12)
                                        .frame(maxWidth: .infinity, alignment: .leading)
                                        .background(Color(uiColor: .secondarySystemBackground))
                                        .clipShape(RoundedRectangle(cornerRadius: 10))
                                }
                            }
                        }
                        
                        // Code rollback preview
                        if viewModel.isLoadingRevertPreview {
                            HStack(spacing: 10) {
                                ProgressView()
                                    .scaleEffect(0.8)
                                Text("正在计算代码变更差异...")
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                            }
                            .frame(maxWidth: .infinity, alignment: .center)
                            .padding(.vertical, 16)
                        } else if let preview = viewModel.revertPreview {
                            if preview.hasCodeChanges {
                                VStack(alignment: .leading, spacing: 10) {
                                    HStack {
                                        Text("代码回退变更")
                                            .font(.system(size: 14, weight: .bold))
                                        
                                        Spacer()
                                        
                                        Text("\(preview.files.count) 个文件")
                                            .font(.system(size: 12, weight: .medium))
                                            .foregroundColor(.secondary)
                                    }
                                    
                                    ForEach(preview.files) { file in
                                        fileChangeCard(file)
                                    }

                                    Toggle(isOn: $conversationOnly) {
                                        Text("仅回滚对话记录，保留本地代码改动")
                                            .font(.system(size: 13.5, weight: .medium))
                                            .foregroundColor(.primary)
                                    }
                                    .tint(.blue)
                                    .padding(.horizontal, 12)
                                    .padding(.vertical, 10)
                                    .background(Color(uiColor: .secondarySystemBackground))
                                    .clipShape(RoundedRectangle(cornerRadius: 10))
                                }
                            } else {
                                HStack(spacing: 8) {
                                    Image(systemName: "checkmark.circle")
                                        .foregroundColor(.green)
                                    Text("无工作区代码变更（仅回退会话与指令记录）")
                                        .font(.system(size: 13))
                                        .foregroundColor(.secondary)
                                }
                                .padding(12)
                                .frame(maxWidth: .infinity, alignment: .leading)
                                .background(Color(uiColor: .secondarySystemBackground))
                                .clipShape(RoundedRectangle(cornerRadius: 10))
                            }
                        }
                    }
                    .padding(16)
                }
                
                if let err = viewModel.undoErrorMessage, !err.isEmpty {
                    HStack(spacing: 8) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .foregroundColor(.red)
                            .font(.system(size: 14))
                        Text(err)
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundColor(.red)
                            .fixedSize(horizontal: false, vertical: true)
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 12)
                    .padding(.vertical, 9)
                    .background(Color.red.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .padding(.horizontal, 16)
                    .padding(.bottom, 10)
                }

                Divider()
                
                // Bottom Action Buttons (Native Material Capsule Style from Image 4)
                HStack(spacing: 12) {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        viewModel.cancelUndoSheet()
                    }) {
                        Text("取消")
                            .font(.system(size: 16, weight: .medium))
                            .foregroundColor(.primary)
                            .frame(maxWidth: .infinity)
                            .frame(height: 50)
                    }
                    .buttonStyle(NativeMaterialCapsuleButtonStyle(isDestructive: false))
                    .disabled(viewModel.isReverting)
                    
                    Button(action: {
                        viewModel.confirmUndo(
                            conversationOnly: conversationOnly,
                            editedResendText: isEditedResend ? editedPromptTrimmed : nil
                        )
                    }) {
                        HStack(spacing: 6) {
                            if viewModel.isReverting {
                                ProgressView()
                                    .progressViewStyle(CircularProgressViewStyle(tint: isEditedResend ? .blue : .red))
                                    .scaleEffect(0.8)
                            }
                            Text(
                                viewModel.isReverting
                                    ? (isEditedResend ? String(localized: "正在撤回并重发...") : String(localized: "正在撤回..."))
                                    : (isEditedResend ? String(localized: "撤回并重发") : String(localized: "确认撤回"))
                            )
                                .font(.system(size: 16, weight: .semibold))
                                .foregroundColor(isEditedResend ? .blue : .red)
                        }
                        .frame(maxWidth: .infinity)
                        .frame(height: 50)
                    }
                    .buttonStyle(NativeMaterialCapsuleButtonStyle(isDestructive: !isEditedResend, isPrimaryAccent: isEditedResend))
                    .disabled(viewModel.isReverting)
                }
                .padding(.horizontal, 16)
                .padding(.vertical, 14)
                .background(.ultraThinMaterial)
            }
            .navigationTitle(isEditedResend ? String(localized: "撤回并重发") : String(localized: "撤回确认"))
            .navigationBarTitleDisplayMode(.inline)
            .onAppear {
                editedPrompt = viewModel.activeUndoMessage?.content ?? ""
                conversationOnly = false
            }
            .onChange(of: viewModel.activeUndoMessage?.id) { _, _ in
                editedPrompt = viewModel.activeUndoMessage?.content ?? ""
                conversationOnly = false
            }
            .sheet(item: $viewingDiffFile) { file in
                DiffViewerSheet(file: file)
            }
        }
    }
    
    @ViewBuilder
    private func fileChangeCard(_ file: RevertPreviewFile) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "doc.text.fill")
                .font(.system(size: 16))
                .foregroundColor(.accentColor)
            
            VStack(alignment: .leading, spacing: 2) {
                Text(file.fileName)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                
                HStack(spacing: 6) {
                    actionBadge(file.actionType)
                    
                    if file.additions > 0 {
                        Text("+\(file.additions)")
                            .font(.system(size: 11, weight: .bold, design: .monospaced))
                            .foregroundColor(.green)
                    }
                    if file.deletions > 0 {
                        Text("-\(file.deletions)")
                            .font(.system(size: 11, weight: .bold, design: .monospaced))
                            .foregroundColor(.red)
                    }
                }
            }
            
            Spacer()
            
            Button("查看 Diff") {
                viewingDiffFile = file
            }
            .font(.system(size: 12, weight: .medium))
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Color.blue.opacity(0.1))
            .foregroundColor(.blue)
            .clipShape(RoundedRectangle(cornerRadius: 6))
        }
        .padding(12)
        .background(Color(uiColor: .secondarySystemBackground))
        .clipShape(RoundedRectangle(cornerRadius: 10))
    }
    
    @ViewBuilder
    private func actionBadge(_ action: String) -> some View {
        let (color, text): (Color, String) = {
            switch action.uppercased() {
            case "CREATE":
                return (.green, String(localized: "新增"))
            case "DELETE":
                return (.red, String(localized: "删除"))
            default:
                return (.blue, String(localized: "修改"))
            }
        }()
        
        Text(text)
            .font(.system(size: 10, weight: .bold))
            .foregroundColor(color)
            .padding(.horizontal, 5)
            .padding(.vertical, 1.5)
            .background(color.opacity(0.12))
            .clipShape(RoundedRectangle(cornerRadius: 3))
    }
}

// MARK: - Apple Native Material Capsule Button Style (Matching Image 4)

public struct NativeMaterialCapsuleButtonStyle: ButtonStyle {
    public var isDestructive: Bool
    public var isPrimaryAccent: Bool
    
    public init(isDestructive: Bool = false, isPrimaryAccent: Bool = false) {
        self.isDestructive = isDestructive
        self.isPrimaryAccent = isPrimaryAccent
    }
    
    public func makeBody(configuration: Configuration) -> some View {
        let tintColor: Color? = isDestructive ? .red : (isPrimaryAccent ? .blue : nil)
        configuration.label
            .background(
                ZStack {
                    Capsule()
                        .fill(.regularMaterial)
                    if let tintColor {
                        Capsule()
                            .fill(tintColor.opacity(configuration.isPressed ? 0.14 : 0.08))
                    }
                }
            )
            .overlay(
                Capsule()
                    .stroke(
                        tintColor != nil
                            ? tintColor!.opacity(configuration.isPressed ? 0.38 : 0.25)
                            : Color.primary.opacity(0.08),
                        lineWidth: 0.5
                    )
            )
            .shadow(
                color: tintColor != nil
                    ? tintColor!.opacity(configuration.isPressed ? 0.05 : 0.12)
                    : Color.black.opacity(configuration.isPressed ? 0.02 : 0.07),
                radius: configuration.isPressed ? 3 : 8,
                x: 0,
                y: configuration.isPressed ? 1 : 2.5
            )
            .scaleEffect(configuration.isPressed ? 0.98 : 1.0)
            .opacity(configuration.isPressed ? 0.88 : 1.0)
            .animation(.easeOut(duration: 0.15), value: configuration.isPressed)
    }
}

