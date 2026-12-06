import SwiftUI

/// 语音连接失败后的提示气泡：给出三条自查建议，并允许一键让智能体排查。
public struct VoiceTroubleshootBubbleView: View {
    var maxAvailableHeight: CGFloat? = nil
    let onRetry: () -> Void
    let onTroubleshoot: () -> Void

    public init(
        maxAvailableHeight: CGFloat? = nil,
        onRetry: @escaping () -> Void,
        onTroubleshoot: @escaping () -> Void
    ) {
        self.maxAvailableHeight = maxAvailableHeight
        self.onRetry = onRetry
        self.onTroubleshoot = onTroubleshoot
    }

    @ViewBuilder
    private func stepsContent(compact: Bool) -> some View {
        let bodyFontSize: CGFloat = compact ? 13.5 : 14.5
        let bodyLineSpacing: CGFloat = compact ? 1.5 : 2.5
        VStack(alignment: .leading, spacing: compact ? 5 : 6) {
            Text("请先在电脑上依次检查：")
                .font(.system(size: bodyFontSize, weight: .medium))
                .foregroundColor(.secondary)

            VStack(alignment: .leading, spacing: compact ? 5 : 7) {
                HStack(alignment: .top, spacing: 8) {
                    Text("1.")
                        .font(.system(size: bodyFontSize, weight: .bold, design: .monospaced))
                        .foregroundColor(.orange)
                    Text("**重新登录**：退出桌面客户端账号，完全关闭后重新打开并登录，授权页勾选全部权限")
                        .font(.system(size: bodyFontSize))
                        .lineSpacing(bodyLineSpacing)
                }
                HStack(alignment: .top, spacing: 8) {
                    Text("2.")
                        .font(.system(size: bodyFontSize, weight: .bold, design: .monospaced))
                        .foregroundColor(.orange)
                    Text("**检查网络与代理**：确保 `*.googleapis.com` 长连接（HTTP/2、gRPC）未被拦截（使用代理时请开启 TUN 模式）")
                        .font(.system(size: bodyFontSize))
                        .lineSpacing(bodyLineSpacing)
                }
                HStack(alignment: .top, spacing: 8) {
                    Text("3.")
                        .font(.system(size: bodyFontSize, weight: .bold, design: .monospaced))
                        .foregroundColor(.orange)
                    Text("**检查电脑麦克风**：系统麦克风权限已开启，默认录音设备正常且未被占用")
                        .font(.system(size: bodyFontSize))
                        .lineSpacing(bodyLineSpacing)
                }
            }
        }
        .fixedSize(horizontal: false, vertical: true)
    }

    public var body: some View {
        let needsCompactScroll = (maxAvailableHeight ?? .infinity) < 440
        let compactMode = (maxAvailableHeight ?? .infinity) < 360
        VStack(alignment: .leading, spacing: compactMode ? 8 : 10) {
            HStack(spacing: 8) {
                Image(systemName: "exclamationmark.triangle.fill")
                    .foregroundColor(.orange)
                    .font(.system(size: 17, weight: .semibold))
                Text("当前无法连接语音")
                    .font(.system(size: 16.5, weight: .bold))
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            if needsCompactScroll {
                let targetScrollHeight: CGFloat = {
                    guard let avail = maxAvailableHeight else { return 150 }
                    return max(88, min(190, avail - 148))
                }()
                ViewThatFits(in: .vertical) {
                    stepsContent(compact: compactMode)
                    ScrollView(.vertical, showsIndicators: true) {
                        stepsContent(compact: compactMode)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .frame(minHeight: targetScrollHeight, idealHeight: targetScrollHeight, maxHeight: .infinity)
                }
                .layoutPriority(1)
            } else {
                stepsContent(compact: false)
            }

            Text("如果都不行，是否让智能体自动排查？")
                .font(.system(size: compactMode ? 13.5 : 14.5, weight: .semibold))
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, compactMode ? 0 : 2)

            HStack(spacing: 12) {
                Spacer()
                Button(action: onRetry) {
                    Text("我再试试")
                        .font(.system(size: 14, weight: .medium))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .background(Capsule().fill(Color.secondary.opacity(0.15)))
                }
                .buttonStyle(.plain)

                Button(action: onTroubleshoot) {
                    Text("一键排查")
                        .font(.system(size: 14, weight: .semibold))
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                        .foregroundColor(.white)
                        .padding(.horizontal, 18)
                        .padding(.vertical, 8)
                        .background(Capsule().fill(Color.indigo))
                }
                .buttonStyle(.plain)
            }
        }
        .padding(compactMode ? 13 : 16)
        .frame(maxHeight: maxAvailableHeight)
        .background(
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .fill(.ultraThinMaterial)
                .overlay(
                    RoundedRectangle(cornerRadius: 18, style: .continuous)
                        .stroke(Color.orange.opacity(0.4), lineWidth: 1)
                )
                .shadow(color: Color.black.opacity(0.08), radius: 8, x: 0, y: 3)
        )
        .padding(.horizontal, 12)
        .padding(.bottom, 6)
    }
}
