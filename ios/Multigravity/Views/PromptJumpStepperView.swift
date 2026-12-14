import SwiftUI

/// 垂直纵向快速定位导航条 (Prompt Jump Stepper)
/// - 浏览长会话时：提供「上一轮」「下一轮（非末轮时）」与独立「快速到底部」圆钮；
/// - 键盘输入态且未在底部时：自动收拢为单枚轻量「快速到底部」圆钮，悬浮于输入框右上方且点击不收起键盘。
public struct PromptJumpStepperView: View {
    public let currentTurn: Int
    public let totalTurns: Int
    public let isAtTop: Bool
    public let isAtLastTurn: Bool
    public let compactBottomOnly: Bool
    
    public let onJumpPrevious: () -> Void
    public let onJumpNextOrBottom: () -> Void
    public let onForceJumpBottom: () -> Void
    public let onForceJumpTop: (() -> Void)?
    
    public init(
        currentTurn: Int,
        totalTurns: Int,
        isAtTop: Bool,
        isAtLastTurn: Bool,
        compactBottomOnly: Bool = false,
        onJumpPrevious: @escaping () -> Void,
        onJumpNextOrBottom: @escaping () -> Void,
        onForceJumpBottom: @escaping () -> Void,
        onForceJumpTop: (() -> Void)? = nil
    ) {
        self.currentTurn = currentTurn
        self.totalTurns = totalTurns
        self.isAtTop = isAtTop
        self.isAtLastTurn = isAtLastTurn
        self.compactBottomOnly = compactBottomOnly
        self.onJumpPrevious = onJumpPrevious
        self.onJumpNextOrBottom = onJumpNextOrBottom
        self.onForceJumpBottom = onForceJumpBottom
        self.onForceJumpTop = onForceJumpTop
    }
    
    public var body: some View {
        let buttonSize: CGFloat = compactBottomOnly ? 38 : 40
        VStack(spacing: 7) {
            if !compactBottomOnly && !isAtTop, let onForceJumpTop {
                // 独立「回到顶部」圆钮：双上箭头，一键跳回开场 Prompt
                Button(action: {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onForceJumpTop()
                }) {
                    Image(systemName: MgySymbol.jumpToTop)
                        .font(.system(size: 14, weight: .bold))
                        .foregroundColor(Color.accentColor)
                        .frame(width: buttonSize, height: buttonSize)
                        .background(.regularMaterial)
                        .clipShape(Circle())
                        .overlay(
                            Circle()
                                .stroke(Color.accentColor.opacity(0.36), lineWidth: 0.85)
                        )
                        .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("mgy.quickJumpTopButton")
                .accessibilityLabel(String(localized: "回到顶部"))
            }

            if !compactBottomOnly && totalTurns >= 2 {
                // 上一轮提问
                Button(action: {
                    guard !isAtTop else { return }
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    onJumpPrevious()
                }) {
                    Image(systemName: "chevron.up")
                        .font(.system(size: 14.5, weight: .bold))
                        .foregroundColor(isAtTop ? Color.secondary.opacity(0.45) : Color.primary.opacity(0.92))
                        .frame(width: buttonSize, height: buttonSize)
                        .background(.regularMaterial)
                        .clipShape(Circle())
                        .overlay(
                            Circle()
                                .stroke(Color.primary.opacity(0.16), lineWidth: 0.7)
                        )
                        .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
                }
                .buttonStyle(.plain)
                .disabled(isAtTop)
                .accessibilityIdentifier("mgy.stepperUpButton")
                .accessibilityLabel(String(localized: "上一轮提问"))

                // 下一轮提问（仅在非最后一轮时展示，避免与下方独立「快速到底部」重复）
                if !isAtLastTurn {
                    Button(action: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        onJumpNextOrBottom()
                    }) {
                        Image(systemName: "chevron.down")
                            .font(.system(size: 14.5, weight: .bold))
                            .foregroundColor(Color.primary.opacity(0.92))
                            .frame(width: buttonSize, height: buttonSize)
                            .background(.regularMaterial)
                            .clipShape(Circle())
                            .overlay(
                                Circle()
                                    .stroke(Color.primary.opacity(0.16), lineWidth: 0.7)
                            )
                            .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
                    }
                    .buttonStyle(.plain)
                    .accessibilityIdentifier("mgy.stepperDownButton")
                    .accessibilityLabel(String(localized: "下一轮提问"))
                }
            }

            // 独立「快速到底部」圆钮：双下箭头，任意轮次与输入态均可一键直达最新
            Button(action: {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onForceJumpBottom()
            }) {
                Image(systemName: MgySymbol.jumpToBottom)
                    .font(.system(size: compactBottomOnly ? 13.5 : 14, weight: .bold))
                    .foregroundColor(Color.accentColor)
                    .frame(width: buttonSize, height: buttonSize)
                    .background(.regularMaterial)
                    .clipShape(Circle())
                    .overlay(
                        Circle()
                            .stroke(Color.accentColor.opacity(0.36), lineWidth: 0.85)
                    )
                    .shadow(color: Color.black.opacity(0.18), radius: 6, x: 0, y: 2.5)
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("mgy.quickJumpBottomButton")
            .accessibilityLabel(String(localized: "直达最新消息"))
        }
        .accessibilityElement(children: .contain)
    }
}
