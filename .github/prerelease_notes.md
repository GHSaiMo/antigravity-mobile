> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.8`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.8`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.8`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.8.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=108`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 139`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（含长对话触控起滑零卡顿/零跳动优化、子代理与全 18 种交互卡片同步、下拉刷新锚定优化与完整 APNs 推送）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.8-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ⚡ `v1.3.9-beta.8` 核心优化与重点修复

- **彻底消除 iOS 超重长对话起滑瞬间卡顿与窗口回填跳动（iOS，#218）**：
  - 移除会触发整树重测的 `@State gestureWindow` 与 `@Environment(\.chatGestureActive)` 广播，改用非观察态 `ChatScrollHUDState` 窗口冻结与 `ChatGestureFreezeCoordinator`，避免每次 `pan.began` 与停滑瞬间全量重排 `ChatView`、`PacedAgentRow` 和 `UnboundedVerticalStackLayout`；
  - `ChatMessageWindow.nextCenter` 改为按字节预算裁剪后的真实窗口高度动态计算回填余量，完整装入时跳过无效回填并在安全半窗内锁定边界；
  - 新增同步 `PendingRefillCompensation` 锚定补偿机制（贯穿 `layoutSubviews`、`placeSubviews` 与非拖拽 `contentOffset` KVO），彻底消除重型长会话滑屏回填跳动，并补充回归单测。
- **优化 iOS / Android 下拉刷新彩虹「M」在上滑回弹时的 Y 轴锚定（iOS / Android）**：
  - 将彩虹「M」下拉刷新动效精准锚定至会话列表 Y 轴，修复上滑滚回时图标偏移与错位。
- **全端合入子代理 / 浏览器权限确认卡冒泡、全 18 种上游交互覆盖与 `browser_upload` 修复（Go 网关 / 通知 / iOS / Web）**：
  - 等待审批的子代理（Browser / `invoke_subagent` / Swarm）权限确认卡自动冒泡至父对话与后台 Watcher，iOS（Build 139）与 Web 端同步解除旧状态门控，实时展示并响应全部 18 种 Antigravity 2.43.0 上游 `RequestedInteraction`；
  - 修复远程批准内置浏览器文件上传（`browser_upload`）时误带未修改 `editedTarget` 导致上游拒绝的问题，并兼容旧版客户端在 `BUSY` / `WAITING_FOR_USER` 状态下的权限确认展示。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.7` 已引入的累计更新（较 `v1.3.8` 正式版）

- **隐藏桌面端一次性 CLI 与隐藏后台任务（#216）**、**全端漫游草稿 `@` 上下文引用解析与标题清洗（#217）**、**可选富文本完成推送 `MGY_PUSH_RICH_COMPLETION` 与 20 语种 FCM 副标题（#215）**、**Apple Watch 表盘 5h/7d 双窗口额度与实时活动直达手表端（#200）**；
- **iOS 超长对话 Push 零卡顿（#213）**、**文件夹排序防自动回退与演示路径清理（#212）**、**桌面 `.pbtxt` 标题翻译竞态自愈（#214）**、**Cockpit 直连切号 / Unified 会话保护 / 回环 CDP 参数保留（#211）**、**Android `SidecarBrowserSheet` 全面屏避让**、**iOS `McpSkillsSheet` 顶部留白修复** 与 **Tasks 精简**；
- **Antigravity `2.43.0` 全面适配**、**全端 20 语种统一本地化与 RTL 精修**、**全链路静默 `/compact` 完成通知**、**桌面等待页防闪烁与「启动 Antigravity」按钮（#208）**、**`mgy cockpit remove` 与英文 CLI 向导（#209 / #210）**；
- **Apple Watch 零配对 iPhone 伴侣模式、原生 watchOS 独立端、多账号总览、20 语种本地化与 watchOS APNs（#200）**；
- **7 款可自定义用户消息气泡配色方案（#206）**、**SF Symbols Style-C 文件图标统一**、**消除 iOS 误报 `(VPN)`**、**后台完成推送愈合** 与 **双数据目录重命名自驱逐修复（#207）**；
- **Localhost 前端开发预览与网页元素拾取器**、**iOS 跨段自由划词**、**Android 原生选字栏引用/侧边追问**、**原生有道智云文本翻译 API（#205）**、**可选远程优雅停止 Antigravity（#203）**、**官方多架构 `mgy-relay` GHCR 镜像（#204）**、**免打扰时段**、**Auto-Compact**、**GitHub Actions CI 进度卡片**、**`/generative_ui`** 与 **Gemini Helium 适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.8`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.8`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.8`（`versionCode 108`）
- **iOS / watchOS**：`1.3.9`（Build `139`，`MGYReleaseVersion = 1.3.9-beta.8`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v240`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.8`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.8.apk` below (same private release signing key, `versionCode=108`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 139`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes heavy-chat touch-begin stall & refill scroll-jump fixes, subagent & 18-type interaction parity, and full APNs push), or sideload `Multigravity-v1.3.9-beta.8-unsigned.ipa` below.

### ⚡ Highlights & Fixes New in `v1.3.9-beta.8`

- **Eliminate Touch-Begin Relayout Stall & Refill Scroll Jump in Heavy iOS Chats (iOS, #218)**:
  - Replaced `@State gestureWindow` and tree-wide `@Environment(\.chatGestureActive)` broadcasts with non-observed `ChatScrollHUDState` window freeze and `ChatGestureFreezeCoordinator`, eliminating full `ChatView.body`, `PacedAgentRow`, and `UnboundedVerticalStackLayout` re-measurement on every pan start and idle transition;
  - Adapted `ChatMessageWindow.nextCenter` refill margins to the actual byte-budget-truncated window size, skipping refills when fully fit and locking clamped boundaries inside the safe half-window;
  - Added synchronous `PendingRefillCompensation` across `layoutSubviews`, `placeSubviews`, and non-dragging `contentOffset` KVO to prevent scroll jumps during heavy-chat window refills, backed by new regression tests in `ChatMessageWindowTests`.
- **Anchor Pull-to-Refresh Rainbow "M" to List Y-Axis on Upward Scroll (iOS & Android)**:
  - Anchors the Antigravity rainbow "M" pull-to-refresh header cleanly to the conversation list Y-axis during upward scroll across both iOS and Android.
- **Full-Stack Delivery of Subagent Interaction Bubbling, All 18 Upstream Interaction Types & `browser_upload` Permission Fix (Go Gateway / Notifier / iOS / Web)**:
  - Ships full iOS (Build 139), Web (SW `v240`), and Gateway support for bubbling waiting subagent permission cards, covering all 18 Antigravity 2.43.0 `RequestedInteraction` variants, normalizing `BUSY`/`WAITING_FOR_USER` status for legacy clients, and omitting unmodified `editedTarget` with one-time scope enforcement on `browser_upload` permissions.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.7` Changes Included (Since `v1.3.8` Stable)

- **Hidden one-shot CLI & background tasks (#216)**, **roaming draft `contextScopeItemMention` & title sanitization (#217)**, **opt-in `MGY_PUSH_RICH_COMPLETION` & 20-locale FCM subtitles (#215)**, **Apple Watch dual 5h/7d complications & Live Activity Watch launch (#200)**;
- **Stall-free iOS long-conversation push transitions (#213)**, **folder sort revert & leaked demo path fix (#212)**, **self-healing `.pbtxt` auto-title translation (#214)**, **Cockpit direct switch / Unified session preservation / loopback CDP relaunch (#211)**, **Android `SidecarBrowserSheet` edge-to-edge inset fix**, **iOS `McpSkillsSheet` layout fix**, and **Tasks tab cleanup**;
- **Antigravity `2.43.0` parity**, **unified 20-locale catalogs & RTL polish**, **silent `/compact` completion alerts**, **flicker-free desktop waiting screen with "Start Antigravity" (#208)**, and **`mgy cockpit remove` / English CLI wizards (#209 / #210)**;
- **Apple Watch zero-pairing iPhone companion mode, standalone watchOS app, multi-account overview, 20-locale localization & watchOS APNs (#200)**;
- **7 customizable user message bubble color presets (#206)**, **SF Symbols Style-C file icons**, **iOS false-positive `(VPN)` fix**, **stuck `RUNNING` push reconciliation**, and **dual data-dir rename self-eviction fix (#207)**;
- **Localhost dev-preview proxy & Web Element Picker**, **iOS cross-paragraph inline selection**, **Android Quote / Side Question toolbar**, **native Youdao Cloud translation API (#205)**, **opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR image (#204)**, **Quiet Hours**, **Auto-Compact**, **GitHub Actions CI cards**, **`/generative_ui`**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.8`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.8` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.8` (`versionCode 108`)
- **iOS / watchOS**: `1.3.9` (Build `139`, `MGYReleaseVersion = 1.3.9-beta.8`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v240`
