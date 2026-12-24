import SwiftUI
import WebKit

extension AppUILanguage {
    var gestureGuideURL: URL {
        // Match the website's localized filenames. Fragments stay on the device.
        let slug = self == .zhHans ? "zh" : rawValue.lowercased()
        let prefix = self == .en ? "" : slug + "-"
        return URL(string: "https://multigravity.app/\(prefix)gestures.html#share&from=ios")!
    }
}

public struct TipsAndGesturesGuideView: View {
    private enum PageState { case loading, ready, offline }
    @State private var page = PageState.loading
    @Environment(\.colorScheme) private var colorScheme
    @State private var settings = AppSettings.shared

    public init() {}

    private func badgeColor(light: Color, dark: Color) -> Color {
        colorScheme == .dark ? dark : light
    }

    public var body: some View {
        Group {
            if page == .offline || settings.isDemoMode {
                offlineGuide
            } else {
                GestureGuidePage(url: AppUILanguage.current.gestureGuideURL) { loaded in
                    page = loaded ? .ready : .offline
                }
                .opacity(page == .loading ? 0 : 1)
                .overlay { if page == .loading { ProgressView() } }
                .task {
                    try? await Task.sleep(for: .seconds(6))
                    if !Task.isCancelled, page == .loading { page = .offline }
                }
            }
        }
        .navigationTitle(String(localized: "手势与使用技巧"))
        .navigationBarTitleDisplayMode(.inline)
    }

    private var offlineGuide: some View {
        List {
            // Header Hero Banner
            Section {
                VStack(spacing: 12) {
                    ZStack {
                        Circle()
                            .fill(Color.orange.opacity(0.15))
                            .frame(width: 60, height: 60)
                        Image(systemName: "lightbulb.fill")
                            .font(.system(size: 28, weight: .semibold))
                            .foregroundColor(.orange)
                    }
                    .padding(.top, 4)

                    Text(String(localized: "使用技巧与快捷手势"))
                        .font(.headline)
                        .foregroundColor(.primary)

                    Text(String(localized: "掌握核心隐蔽手势与快捷操作，无需繁琐步骤，在日常交互中获得更高效的陪伴体验。"))
                        .font(.subheadline)
                        .foregroundColor(.secondary)
                        .multilineTextAlignment(.center)
                        .padding(.horizontal, 8)
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)
                .listRowBackground(Color.clear)
            }

            // 1. 会话列表管理
            Section(header: Text(String(localized: "会话列表管理"))) {
                TipRow(
                    icon: "trash.fill",
                    badgeColor: badgeColor(
                        light: .red,
                        dark: Color(red: 0.66, green: 0.36, blue: 0.36) // 深色模式保持灰调砖红
                    ),
                    title: String(localized: "左滑会话卡片"),
                    description: String(localized: "向左轻扫任意会话，呼出快捷删除操作。")
                )
                TipRow(
                    icon: "pin.fill",
                    badgeColor: badgeColor(
                        light: .orange,
                        dark: Color(red: 0.68, green: 0.48, blue: 0.32) // 深色模式保持灰调暖橙
                    ),
                    title: String(localized: "右滑固定置顶"),
                    description: String(localized: "向右轻扫会话卡片，一键将当前重点会话固定在列表最顶端。")
                )
                TipRow(
                    icon: "plus.circle.fill",
                    badgeColor: badgeColor(
                        light: .indigo,
                        dark: Color(red: 0.42, green: 0.44, blue: 0.72)
                    ),
                    title: String(localized: "单手悬浮快捷新建"),
                    description: String(localized: "可在「设置 → 首页界面」开启首页悬浮「+」：轻点直达默认工作区新建会话；原地按住不动可滑选常用工作区、纯对话或全部工作区；直接拖动可自由调整高度与左右吸边位置并自动记住。")
                )
                TipRow(
                    icon: "folder.fill",
                    badgeColor: badgeColor(
                        light: Color(red: 0.06, green: 0.73, blue: 0.51), // 浅色模式恢复清透翡翠绿
                        dark: Color(red: 0.35, green: 0.50, blue: 0.44) // 深色模式保持沉稳鼠尾草绿
                    ),
                    title: String(localized: "工作区折叠分组与秒开新会话"),
                    description: String(localized: "轻点工作区标题即可折叠或展开对应项目的会话，点击标题右侧「+」直接在该工作区发起新对话；长按工作区标题还可置顶工作区或一键收起全部。")
                )
                TipRow(
                    icon: "arrow.up.arrow.down",
                    badgeColor: badgeColor(
                        light: .indigo,
                        dark: Color(red: 0.42, green: 0.44, blue: 0.72)
                    ),
                    title: String(localized: "长按拖动排序与左缘工作区抽屉"),
                    description: String(localized: "按住会话卡片或工作区标题触发原生震动后即可上下拖动排序（即使已弹出快捷菜单也可直接拖走）；从首页左侧边缘向右滑拉出工作区抽屉，非边缘右滑卡片则触发置顶。")
                )
                if settings.cardIconWorkspaceFilterEnabled {
                    TipRow(
                        icon: "folder.badge.gearshape",
                        badgeColor: badgeColor(
                            light: .teal,
                            dark: Color(red: 0.34, green: 0.56, blue: 0.56)
                        ),
                        title: String(localized: "点击左下角项目图标"),
                        description: String(localized: "精准轻按卡片左下角的文件夹或气泡图标，一键聚合筛选该项目的所有会话；在聚合模式下，下拉菜单可切换会话排序，点击「新建对话」即可直接在该项目里新建对话。")
                    )
                }
                TipRow(
                    icon: "archivebox.fill",
                    badgeColor: badgeColor(
                        light: Color(red: 0.39, green: 0.45, blue: 0.55), // 浅色模式与左滑归档按钮一致的石板灰蓝
                        dark: Color(red: 0.35, green: 0.40, blue: 0.47) // 深色模式保持沉稳低饱和石板灰蓝
                    ),
                    title: String(localized: "左滑归档会话"),
                    description: String(localized: "向左轻扫会话卡片可一键归档，保持列表清爽；在聚合模式下选择「已归档」，即可随时找到已归档的会话。")
                )
                TipRow(
                    icon: "desktopcomputer",
                    badgeColor: badgeColor(
                        light: .indigo,
                        dark: Color(red: 0.38, green: 0.44, blue: 0.62)
                    ),
                    title: String(localized: "多主机快捷切换"),
                    description: String(localized: "长按顶部「Multigravity」标题并下滑可添加或切换多台电脑网关；绑定 2 台及以上主机后，左右轻扫标题可快速轮换，列表上滑收拢后轻点居中主机名也可一键展开切换面板。")
                )
                TipRow(
                    icon: "gearshape.fill",
                    badgeColor: badgeColor(
                        light: Color(red: 0.28, green: 0.52, blue: 0.78),
                        dark: Color(red: 0.34, green: 0.48, blue: 0.64)
                    ),
                    title: String(localized: "长按设置导出诊断报告"),
                    description: String(localized: "短按首页左上角齿轮打开设置；长按可一键生成脱敏的 .md 诊断报告（含近期崩溃与主线程卡死栈、文件传输记录、客户端与网关日志）并调起分享转发排障。")
                )
            }

            // 2. 对话与模型调度
            Section(header: Text(String(localized: "对话与模型调度"))) {
                TipRow(
                    icon: "arrow.triangle.2.circlepath",
                    badgeColor: badgeColor(
                        light: .blue,
                        dark: Color(red: 0.32, green: 0.48, blue: 0.64) // 深色模式保持灰调柔蓝
                    ),
                    title: String(localized: "短按模型胶囊"),
                    description: String(localized: "轻按输入框上方的模型胶囊，在已设定的首选与次选模型（如 Gemini / Claude）之间一键极速轮换。")
                )
                TipRow(
                    icon: "sparkles",
                    badgeColor: badgeColor(
                        light: .indigo,
                        dark: Color(red: 0.42, green: 0.44, blue: 0.72) // 深色模式保持灰调靛蓝
                    ),
                    title: String(localized: "提示词建议胶囊"),
                    description: String(localized: "默认短按填入输入框方便修改、长按 1.2 秒待进度条走满后直接发送（提前松手取消防误触）；也可在「设置 → 智能辅助」开启轻点直接发送。")
                )
                TipRow(
                    icon: "hand.tap.fill",
                    badgeColor: badgeColor(
                        light: Color(red: 0.87, green: 0.45, blue: 0.26), // 浅色模式 Claude 品牌暖橙 (#DE7342)
                        dark: Color(red: 0.66, green: 0.43, blue: 0.33) // 深色模式低饱和 Claude 陶土橙 (#A86E54)
                    ),
                    title: String(localized: "长按模型胶囊上滑"),
                    description: String(localized: "按住模型胶囊 0.2 秒后向上滑动，即可呼出全量模型转盘与思考强度选单，松手即刻选定。")
                )
                TipRow(
                    icon: "text.badge.plus",
                    badgeColor: badgeColor(
                        light: .teal,
                        dark: Color(red: 0.28, green: 0.49, blue: 0.52) // 深色模式保持灰青水鸭
                    ),
                    title: String(localized: "Workflow 提示词模板"),
                    description: String(localized: "短按打开满屏提示词模板库；长按上滑可极速将高频工程模板填入输入框。")
                )
                TipRow(
                    icon: "wrench.and.screwdriver.fill",
                    badgeColor: badgeColor(
                        light: .indigo,
                        dark: Color(red: 0.35, green: 0.44, blue: 0.50) // 深色模式保持蓝灰深青
                    ),
                    title: String(localized: "会话右上角工具与任务看板"),
                    description: String(localized: "轻点秒开控制看板，随时查看当前 MCP 工具、技能、插件、定时与后台任务；长按可快捷切换当前对话权限模式（请求审批 / 智能自动 / 全自动）、复制会话 ID 或开启旁路提问。")
                )
            }

            // 3. 附件与媒体
            Section(header: Text(String(localized: "照片与媒体功能"))) {
                TipRow(
                    icon: "photo.on.rectangle.angled",
                    badgeColor: badgeColor(
                        light: .green,
                        dark: Color(red: 0.38, green: 0.50, blue: 0.38) // 深色模式保持灰橄榄绿
                    ),
                    title: String(localized: "相册顶部标题切换文件夹"),
                    description: String(localized: "在照片选择抽屉中，轻点顶部「最近项目」标题即可呼出相册选择器，精准定位「截屏」或指定相册，无需无休止向上滑动。")
                )
                TipRow(
                    icon: "mic.fill",
                    badgeColor: badgeColor(
                        light: Color(red: 0.90, green: 0.34, blue: 0.30),
                        dark: Color(red: 0.65, green: 0.38, blue: 0.42) // 深色模式保持灰调干枯玫瑰
                    ),
                    title: String(localized: "双模语音交互"),
                    description: String(localized: "在「设置 → 语音」中开启「实时语音对话」后，输入框为空且空闲时轻按右下角语音按钮开启实时全双工语音通话；按住说话可流式语音听写转文字，松手自动结束。")
                )
            }
        }
    }
}

/// Read-only website in the existing settings destination, isolated from gateway cookies and credentials.
private struct GestureGuidePage: UIViewRepresentable {
    let url: URL
    let onLoad: (Bool) -> Void

    func makeCoordinator() -> Coordinator { Coordinator(onLoad) }

    func makeUIView(context: Context) -> WKWebView {
        let configuration = WKWebViewConfiguration()
        configuration.websiteDataStore = .nonPersistent()
        let view = WKWebView(frame: .zero, configuration: configuration)
        view.navigationDelegate = context.coordinator
        view.load(URLRequest(url: url, timeoutInterval: 6))
        return view
    }

    func updateUIView(_ view: WKWebView, context: Context) {}

    static func dismantleUIView(_ view: WKWebView, coordinator: Coordinator) {
        view.navigationDelegate = nil
        view.stopLoading()
    }

    @MainActor final class Coordinator: NSObject, WKNavigationDelegate {
        let onLoad: (Bool) -> Void
        init(_ onLoad: @escaping (Bool) -> Void) { self.onLoad = onLoad }

        func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction) async -> WKNavigationActionPolicy {
            guard action.targetFrame?.isMainFrame == true, let url = action.request.url,
                  url.scheme == "https", url.host == "multigravity.app", url.port == nil,
                  url.path.wholeMatch(of: #/\/(?:[a-z-]+-)?gestures\.html/#) != nil else { return .cancel }
            return .allow
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            // Also reject a soft 404 or an incomplete guide during a site rollout.
            webView.evaluateJavaScript("document.documentElement.dataset.gestures === 'ready'") { [weak self] result, _ in
                self?.onLoad(result as? Bool == true)
            }
        }

        func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
            if (error as NSError).code != NSURLErrorCancelled { onLoad(false) }
        }

        func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
            if (error as NSError).code != NSURLErrorCancelled { onLoad(false) }
        }

        func webViewWebContentProcessDidTerminate(_ webView: WKWebView) { onLoad(false) }
    }
}

private struct TipRow: View {
    let icon: String
    let badgeColor: Color
    let title: String
    let description: String

    var body: some View {
        HStack(alignment: .top, spacing: 14) {
            ZStack {
                RoundedRectangle(cornerRadius: 7, style: .continuous)
                    .fill(badgeColor)
                    .frame(width: 30, height: 30)

                Image(systemName: icon)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(.white)
            }
            .padding(.top, 2)

            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundColor(.primary)

                Text(description)
                    .font(.system(size: 13))
                    .foregroundColor(.secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.vertical, 4)
    }
}
