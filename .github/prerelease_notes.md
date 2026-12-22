> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.3`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.3`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.3`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.3.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=103`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 130`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（带完整 iOS/watchOS APNs 推送、20 语种 Apple Watch 独立端与灵动岛）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.3-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.9-beta.3` 新增功能与核心升级

- **Localhost 开发预览反向代理与网页元素拾取器（Go / Web / iOS / Android）**：
  - 网关新增本机开发服务反向代理，支持在手机端直接预览电脑 `localhost` Web 项目；
  - 开发预览内置 **Web 元素拾取器（Element Picker）**，点选页面 DOM 元素即可一键引用回对话上下文，同步新增 Tasks 标签页控制与 `/browser` 斜杠命令快捷复制。
- **原生跨段文本自由选中与「引用 / 侧边追问」工具栏（iOS / Android）**：
  - **iOS**：将 AI 气泡内连续标题、段落与嵌套列表合并为统一 TextKit 1 选中视图，支持零抖动跨段拖拽划词、精确字形命中判定、精简三项浮动菜单（**复制 / 引用 / 侧边追问**）与空白处原生右键菜单（并改用纯 SwiftUI 预览，彻底消除超长滚动气泡离线 `_UITextTiledLayer` 空白瓦片），同时优化换行行内代码胶囊与长文件名防孤立圆点；
  - **Android**：在原生文本选择工具栏中新增 **引用（Quote）** 与 **侧边追问（Side Question）** 快捷入口，并修复行内 `FocusRequester` 过早触发导致的崩溃。
- **Antigravity 品牌「M」彩虹弹簧下拉刷新动效（iOS / Android / Web）**：
  - 全端上线 Antigravity 品牌「M」下拉刷新动效，支持绑定垂直位移的 7 色彩虹弹簧幻影、边缘毛玻璃渐隐、快甩绽放、反重力轻盈离场与 iOS 大标题叠加层，并修复连续快速下拉死锁。
- **原生有道智云文本翻译 API 支持与机器翻译加固（Go / Web / iOS / Android，Refs #205）**：
  - 新增有道智云 v3 文本翻译通道（SHA256 签名、`/api` 双并发与 `/v2/api` 批量模式、20 语种映射、411/412 冷却与双密钥脱敏），并在桌面弹窗、Web PWA、iOS 与 Android 统一提供 `AppKey` + `AppSecret` 双栏直配界面；
  - 透出脱敏后的机器翻译错误详情、加固 Fake-IP / 代理路由，并在上游返回 `404 not_found` 时永久跳过自动标题翻译。
- **安装包下载支持、64×64 文件图标统一与 Apple Watch 全 20 语种本地化（Go / Web / iOS / watchOS / Android）**：
  - 支持常见安装包文件下载、对齐裸本地路径白名单、全端统一 64×64 文件类型图标并严格隔离 Android Play 渠道 APK 安装策略；
  - 完成 iOS Apple Watch 设置页、`MultigravityWatch` 独立表端与 `MultigravityWatchWidgets` 表盘复杂功能的全 20 语种本地化。

### 🐛 `v1.3.9-beta.3` 稳定性、选路与传输修复

- **多直连极速选路、固定 LAN 防覆写与待机原因诊断（iOS / Android）**：
  - 防止固定 LAN 地址被意外覆写，支持在多条直连通道（如局域网与 Tailscale 子网路由）间自动优选最快路线，并在网络诊断页清晰展示各通道待机原因。
- **网关重启防额度冻结（Go / Web / iOS / Android）**：
  - 引入单调递增 `account_epoch` 与客户端重定基线机制，彻底解决网关重启后手机端额度状态冻结不刷新的问题。
- **中继大流分片写入与 E2EE HTTP/2 错误保留（Go / Android）**：
  - 对大体积中继流写入实施分片发送、在 EOF 时清理 POST 读超时并完整保留 E2EE HTTP/2 传输层错误信息。
- **访客外链完整历史流式加载与 CI 卡片时间轴锚定（Go / Web / iOS / Android）**：
  - 访客外链分享从起点完整流式加载历史对话，不再受 15 条截断限制；
  - GitHub Actions CI 进度卡片按时间顺序精准锚定在对话时间轴中，并修复 iOS 展开菜单导致列表滚回顶部的问题；
  - 加固 Web Sidecar 面板 `frame.removeAttribute` 空值保护、替换脆弱墙钟性能断言为确定性校验，并修复 `release.yml` 跳过 `build-ios` 误连带跳过下游任务的问题。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.2` 已引入的累计更新（较 `v1.3.8` 正式版）

- **原生独立 Apple Watch（watchOS）伴侣端、WidgetKit 表盘复杂功能与 watchOS APNs 推送（#200）**；
- **可选「远程优雅停止 Antigravity」控制（#203）**、**官方多架构 `mgy-relay` GHCR Docker 镜像（#204）** 与 **网关级「免打扰时段（Quiet Hours）」**；
- **超长用户提问 6 行折叠与吸顶收起**、**E2EE 解密限流精准区分与 `Retry-After` 退避**、**HTTPS_PROXY Fake-IP 放行（#202）** 与 **KaTeX 渲染修复（#199）**；
- **Auto-Compact 阈值自动压缩与冷缓存空闲预压缩**、**内联 GitHub Actions CI 实时进度卡片与完成推送**、**解锁 `/generative_ui`**、**锁屏直接回复单问题 AskQuestion**、**5 分钟 Prompt Cache 倒计时**、**发送按钮长按三态投递覆盖**、**原生 E2EE 回环 Sidecar 浏览器** 与 **Gemini Helium 四端适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.3`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.3`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.3`（`versionCode 103`）
- **iOS / watchOS**：`1.3.9`（Build `130`，`MGYReleaseVersion = 1.3.9-beta.3`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v233`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.3`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.3.apk` below (same private release signing key, `versionCode=103`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 130`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes 20-language standalone Apple Watch app & watchOS APNs), or sideload `Multigravity-v1.3.9-beta.3-unsigned.ipa` below.

### ✨ Highlights New in `v1.3.9-beta.3`

- **Localhost Dev-Preview Reverse Proxy & Web Element Picker (Go / Web / iOS / Android)**:
  - Reverse-proxies local `localhost` dev servers through the gateway for live mobile web previews;
  - Adds an interactive **Web Element Picker** inside dev preview to tap and quote DOM elements directly into chat, plus Tasks tab controls and `/browser` slash command copy.
- **Native Cross-Paragraph Text Selection & Quote / Side Question Toolbar (iOS / Android)**:
  - **iOS**: Coalesces contiguous headings, paragraphs, and nested lists in AI bubbles into a single TextKit 1 selectable view with zero height jitter, exact glyph ink hit-testing, a streamlined 3-action floating edit menu (**Copy / Quote / Side Question**), native blank-area `.contextMenu` with pure-SwiftUI preview (eliminating blank offscreen `_UITextTiledLayer` tiles on tall scrolled bubbles), and tightened wrapped inline code pills;
  - **Android**: Adds **Quote** and **Side Question** (`/btw`) actions directly into the native text selection toolbar and defers inline `FocusRequester` until `BasicTextField` mounts to prevent crashes.
- **Antigravity Brand "M" Rainbow Spring Pull-to-Refresh (iOS / Android / Web)**:
  - Introduces the Antigravity brand "M" pull-to-refresh animation bound directly to vertical offset with 7-color spectral phantoms, frosted-edge collapse fade, fast-flick bloom, weightless anti-gravity exit, iOS large-title overlay, and consecutive rapid-pull deadlock prevention.
- **Native Youdao Cloud Text Translation API & Proxy Hardening (Go / Web / iOS / Android, Refs #205)**:
  - Adds the Youdao Cloud v3 text translation provider (SHA256 signing, `/api` concurrent & `/v2/api` batch modes, 20-locale target mapping, 411/412 cooldown, dual-secret redaction) with dual-input (`AppKey` + `AppSecret`) config UI across Desktop modal, Web PWA, iOS, and Android;
  - Surfaces redacted machine-translate errors, hardens Fake-IP/proxy routing, and permanently skips auto-title translation on upstream `404 not_found`.
- **Installer Downloads, Unified 64×64 File Icons & 20-Language Apple Watch Localization (Go / Web / iOS / watchOS / Android)**:
  - Enables installer downloads, aligns the bare local path allowlist, unifies 64×64 file icons across clients, and isolates Android Play APK installation policy;
  - Completes 20-language localization across iOS Apple Watch settings, the standalone `MultigravityWatch` app, and `MultigravityWatchWidgets` complications.

### 🐛 Stability, Routing & Transport Fixes in `v1.3.9-beta.3`

- **Fastest Multi-Direct Route Election, Pinned LAN Protection & Standby Diagnostics (iOS / Android)**:
  - Prevents pinned LAN addresses from being overwritten, automatically elects the fastest multi-direct route (e.g., LAN vs. Tailscale subnet router), and reports clear standby reasons in network diagnostics.
- **Prevent Quota Freeze Across Gateway Restarts (Go / Web / iOS / Android)**:
  - Introduces a monotonic `account_epoch` with client re-baselining so quota tracking stays fresh across gateway restarts.
- **Relay Stream Chunking & E2EE HTTP/2 Error Fidelity (Go / Android)**:
  - Chunks large relay stream writes, clears POST read deadlines on EOF, and preserves E2EE HTTP/2 transport errors.
- **Full Guest-Share History & Chronological CI Card Anchoring (Go / Web / iOS / Android)**:
  - Streams full shared history from the anchor without 15-message truncation;
  - Anchors GitHub Actions CI cards chronologically in chat timelines and prevents iOS menu scroll resets;
  - Guards `frame.removeAttribute` in Web sidecar sheets, replaces flaky wall-clock perf assertions with deterministic invariants, and prevents skipped `build-ios` from skipping downstream release jobs.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.2` Changes Included (Since `v1.3.8` Stable)

- **Native standalone watchOS companion app, WidgetKit complications & watchOS APNs routing (#200)**;
- **Opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR Docker image (#204)**, and **gateway-level Quiet Hours**;
- **6-line collapsible long user prompts**, **distinct `e2ee_decrypt_rate_limited` diagnostics with `Retry-After` cooldown**, **HTTPS Fake-IP proxy fix (#202)**, and **KaTeX rendering fix (#199)**;
- **Auto-Compact threshold & cold-cache idle pre-compaction**, **inline GitHub Actions CI progress cards**, **unlocked `/generative_ui`**, **lock-screen AskQuestion quick reply**, **5-min Prompt Cache countdown**, **long-press 3-state send delivery override**, **native E2EE loopback Sidecar browser**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.3`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.3` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.3` (`versionCode 103`)
- **iOS / watchOS**: `1.3.9` (Build `130`, `MGYReleaseVersion = 1.3.9-beta.3`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v233`
