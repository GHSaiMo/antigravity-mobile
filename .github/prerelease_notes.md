> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.4-beta.4`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与测试用户，**不会推送给正式版用户**；`mgy update`、Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至最新测试版**：
>   - 已安装用户：`mgy update --beta`（如已安装 `v1.3.4-beta.1` / `beta.2` / `beta.3` 可直接无缝升级至 `v1.3.4-beta.4`；后续发布 `v1.3.4` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.4-beta.4.apk` 覆盖安装（使用与正式版相同的私有签名密钥，`versionCode=74`，正式版发布后应用内更新将自动平滑拉回正式版）。
> - **iOS 测试与自签安装**：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.3.4 Build 89`，国区可用，完整支持远程 APNs 推送与灵动岛实时活动）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.4-beta.4-unsigned.ipa`（`1.3.4 Build 89`，含全部 14 语种与 Wave 1+2 移动端安全加固；自签包不含官方远程 APNs 推送）。

---

## 🆕 `v1.3.4-beta.4` 新增更新（较 `beta.3`）

### 🚀 推送中继、双上游与版本守卫

- **统一 APNs + FCM 无状态推送中继与 Android 原生 FCM v1**：上线双 GCP 节点统一推送中继与 Cloudflare 兜底通道，Android 正式接入 FCM v1 离线推送，并新增每小时推送统计日志；iOS 灵动岛 APNs 引入分级退避、启动防抖、前台/桌面精准抑推与原生计时器大幅压降无效推送量。
- **单进程双上游模式（`-dual` / `MGY_DUAL_UPSTREAM=1`）**：支持在同一台电脑上同时桥接 Antigravity 桌面端与 `agy` CLI 会话。
- **网关版本一致性守卫与 Beta 自更新通道**：全端上线 `GatewayVersionGuard`（自动识别网关落后版本并支持交由 Agent 一键协助升级），移动端支持自由切换 Stable / Rolling Beta 更新检测。
- **外部推送通道全面补齐（感谢 `@gaoLfun` PR #123 / #124 / #125）**：新增原生 **Discord / Slack** 通道与 4×4 语种自适应排布；iOS & Android 补齐原生「外部推送通道」设置页、开启外部推送时可选自动静音 App 推送、支持在界面直接开关环境变量配置的外部通道；Bark 4 色内置状态图标全面对齐灵动岛 SF Symbols 并附带 `?v=2` 破除 iOS 图标缓存。

### 🎨 全端界面交互升级与原生修图

- **Android 原生 Canvas 快捷修图与标注**：发图前支持原生裁剪、涂鸦与标记，补齐与 iOS PencilKit 对等体验。
- **设置页三段式重构 & 首页额度条前置**：设置页重组为「首页视图 / 对话界面 / 输入与交互」，将 5h 额度条前置至首页筛选栏上方并支持长按快捷切换（含长按提示与分支徽章）；iOS 按最近活跃排序支持解除项目分组顺序锁定（感谢 `@hi-craft` PR #132）；桌面工作台新增侧边栏状态筛选栏开关（感谢 `@raymond89huang-prog` PR #133）。
- **细节与多语种打磨**：单条消息气泡改为纯本地导出原始 Markdown（不再误导整段轨迹）；自动货币模式优先按当前界面语种显示本币；修复 14 语种漏翻与长语种排版挤压；消除里程表数字滚停闪烁；iOS 附件选择器 `+` 胶囊居中并统一液态玻璃主蓝。

### 🔧 稳定性、安全与跨平台修复

- **iOS 深度修复（感谢 `@SKBL5694` PR #129 / #130 / #131）**：消除 `glassEffect` 与 `NavigationRequestObserver` 逐帧 SwiftUI 重入；修复流式状态清理、并行子代理卡片冻结、撤回重发队列与终端 WS 切换异常；修复删除会话失败时缓存提前清理、只读子代理视频封面/弹窗层级与 Markdown 表格/样式探测回退。
- **网关 / Relay / Web / CLI 修复（感谢 `@HelloWorldGitHub114` PR #122、`@raymond89huang-prog` PR #134）**：修复非 `-dual` 默认模式下 typed-nil `CLIInsp` 导致的根路径空指针崩溃（502）及同类 `CLISupervisor` 接口判空问题；修复 Issue #128（审批关闭、Git 撤回、`.pbtxt` 标题转义、流指纹与浏览器截图路由）与 Web 端动作探测死锁、搜索清空卡死、归档路由和懒加载重试；Relay 新增单 IP 24h 防绕过限额与 `tunnel_quota_exceeded` 诊断并修复 `/connect-websocket` 204 预检及桌面工作台 SPA 刷新；CLI 补全 `pair`/`list`/`clear`/`update` 的 v1 `--json` 契约并修复 Windows CI 测试兼容；Android 将 `GatewayVersionGuard` SharedPreferences I/O 移出主线程。

---

## 🇨🇳 简体中文累计亮点（较 `v1.3.3` 新增）

- **Phase 1–3 全端极致性能重构**：增量轨迹/摘要与 `delta=2` 帧、首屏 `bootstrap` 聚合、Relay `yamux` 帧合并与池化 E2EE、iOS/Android/Web 内存 OOM 与重组治理、`100x` Web i18n 查表提速。
- **Antigravity 2.38 / 2.39 全端适配（#83 / #107 / #109）**：3 档权限预设（`Request Review` / `Auto` / `Turbo`）、个人 Gemini API Key（BYOK）、Git Worktree 分叉与 `Forked from` 回跳、全局 Orchestrator 执行器模型选择器、虚拟项目、设置搜索、远端项目/技能/插件管理、终端 OSC 标题、已发消息编辑重发与 16 币种实时汇率。
- **Wave 2 全栈安全加固（#89 / #90 / #94）**：严格 PWA CSP 与独立不透明 `<agent-embed>` 沙箱、iOS 完整补齐 Wave 1+2 安全加固与 14 语种、`internal/securefile` 私有密钥安全落盘与 Windows DACL、全量开启 `windows-latest` CI（感谢 `@alittlemoyu` #116/#120/#121）。
- **离线 KaTeX、Hooks、5 模式分组与切号权限保留（#76–#115）**：离线 KaTeX 数学公式与 `\mathcal` 修复、Lifecycle Hooks UI、压缩按项目 Rehydration、5 模式会话分组、多宿主机管理、Sidecar E2EE SSE 与切号权限预设保留（`6a1ac713`）。

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and in-app stable updaters).
> - **Gateway CLI**: run `mgy update --beta` (or install fresh with `MGY_CHANNEL=beta`); run `mgy update` when `v1.3.4` Stable ships to return seamlessly to Stable.
> - **Android**: install `Multigravity-v1.3.4-beta.4.apk` below (signed with the same private release keystore, `versionCode=74`, upgrades seamlessly back to Stable).
> - **iOS**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.3.4 Build 89` with full APNs & Live Activities), or sideload `Multigravity-v1.3.4-beta.4-unsigned.ipa` below (`1.3.4 Build 89`, all 14 locales + Wave 1 & 2 mobile hardening).

### 🆕 What's New in `v1.3.4-beta.4` (Since `beta.3`)

- **🚀 Unified APNs + FCM Push Relay, Dual Upstream & Version Guard**:
  - Shipped the dual-node GCP unified APNs+FCM stateless push relay with Cloudflare fallback, native Android FCM v1 push delivery, hourly push stats logging, and stepped Live Activity APNs backoff/foreground suppression.
  - Added opt-in single-process Dual Desktop + CLI upstream mode (`-dual` / `MGY_DUAL_UPSTREAM=1`) and cross-platform `GatewayVersionGuard` with Beta channel self-update & Agent-assisted upgrade handoff.
  - Expanded external push channels (thanks `@gaoLfun` PR #123/#124/#125) with native Discord/Slack support, native iOS & Android external push settings UI, opt-in auto-mute of App push, toggles for env-configured channels, and unified 4-color Bark status icons (`?v=2` cache-busting).
- **🎨 Cross-Platform UI Polish & Native Android Image Editor**:
  - Added a native Canvas quick image editor (crop & markup) on Android matching iOS PencilKit.
  - Refactored Settings into Home View / Chat Interface / Input & Interaction, moved the 5h quota bar above home filters with long-press quick toggles & branch badge, added optional unlocked project folder order under Recent Activity sort on iOS (thanks `@hi-craft` PR #132), and added a Desktop sidebar status filter bar toggle (thanks `@raymond89huang-prog` PR #133).
  - Fixed single-bubble local raw Markdown export, auto currency selection by active UI locale, 14-locale i18n leaks & verbose-locale layouts, and odometer finish flicker.
- **🔧 Reliability, Security & CLI Fixes**:
  - **iOS** (thanks `@SKBL5694` PR #129/#130/#131): eliminated `glassEffect`/`NavigationRequestObserver` per-frame SwiftUI re-entrancy; fixed streaming state cleanup, parallel subagent card freeze, revert-resend queue, terminal WS switch, delete rollback, read-only subagent video/modal hoisting, and Markdown table/style probe rewind.
  - **Gateway / Relay / Web / CLI** (thanks `@HelloWorldGitHub114` PR #122, `@raymond89huang-prog` PR #134): fixed the non-`-dual` typed-nil `CLIInsp` root-handler panic (502) and sibling `CLISupervisor` interface nil normalization; resolved Issue #128 (approval dismissal, git discard, `.pbtxt` escaping, stream fingerprint, browser screenshot route) and Web action-probe deadlock / search-clear lockup / lazy retry; added Relay per-IP 24h anti-bypass quota & `tunnel_quota_exceeded` diagnostics plus `/connect-websocket` 204 priming; completed CLI v1 `--json` contract (`pair`/`list`/`clear`/`update`), Windows CI test portability, and Android off-main-thread `GatewayVersionGuard` I/O.

### ✨ Cumulative Highlights Since `v1.3.3`

- **Phase 1–3 Full-Stack Performance Overhaul** (`delta=2`, bootstrap aggregation, yamux coalescing, pooled E2EE, OOM & recomposition guards, 100x faster Web i18n).
- **Antigravity 2.38 / 2.39 Adoption & Wave 2 Security Hardening**: 3-tier permission presets, BYOK Gemini API Key, Git Worktree fork selector, global Orchestrator executor picker, Virtual Projects, in-sheet edit-and-resend, 16-currency live FX, strict PWA CSP + isolated embed sandbox, full iOS Wave 1+2 hardening & 14 locales, `internal/securefile`, and full `windows-latest` CI.
- **Offline KaTeX, Hooks, 5-Mode Grouping & Account-Switch Permission Preservation**: offline KaTeX across docs/thinking/LaTeX, Lifecycle Hooks UI, per-project post-compact rehydration, 5-mode grouping, multi-host management, Sidecar E2EE SSE, and preserved permission presets across account switches (`6a1ac713`).
