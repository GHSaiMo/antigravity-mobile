> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.3.9-beta.7`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（仅面向尝鲜与验证用户，**不会推送给正式版用户**；`mgy update`、正式版 Android 应用内检查更新、Homebrew 与 WinGet 均自动跳过测试版）。
> - **桌面网关更新至 `v1.3.9-beta.7`**：
>   - 已安装用户：`mgy update --beta`（后续发布 `v1.3.9` 正式版后运行 `mgy update` 即可无缝升回正式版）
>   - 首次一键安装（macOS / Linux）：`MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`
>   - 首次一键安装（Windows PowerShell）：`$env:MGY_CHANNEL="beta"; irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex`
> - **自建中继 Docker 镜像（`mgy-relay` 测试通道）**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.3.9-beta.7`，多架构 `linux/amd64` + `linux/arm64`，与正式版 `:latest` 完全隔离）。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.9-beta.7.apk` 覆盖安装（沿用正式版私有签名密钥，`versionCode=107`；测试版自动追踪滚动 Beta，正式版发布后平滑切回正式版）。
> - **iOS / watchOS 测试与自签安装**（`1.3.9 Build 137`）：
>   - **推荐**：加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（含 Apple Watch 表盘双窗口额度与实时活动直达手表端、全端漫游草稿引用清洗与完整 APNs 推送）；
>   - **自签 / 巨魔侧载**：下载下方 `Multigravity-v1.3.9-beta.7-unsigned.ipa`（自签包不含官方远程 APNs 推送；免费 Apple ID 自签时移除扩展即可）。

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.9-beta.7` 新增特性与重点修复

- **修复子代理 / 浏览器权限确认卡与推送漏报，并补齐上游全部 18 种交互类型（Go 网关 / 通知 / Web）**：
  - 将等待审批的子代理（含 Browser / `invoke_subagent` / Swarm）权限确认卡自动冒泡至父对话与后台 Watcher，修复父对话静默等待子代理时漏发审批推送与移动端不显示确认卡的问题，并透明兼容旧版移动端直接点击批准/拒绝；
  - 补全 Antigravity 2.43.0 上游剩余 11 种 `RequestedInteraction`（含 `sendCommandInput`、`openBrowserUrl`、`browserAction`、`executeBrowserJavascript`、`deploy` 等），跳过空壳交互节点并让同步骤权限变更即时触发流指纹更新；
  - 兼容上游 `CASCADE_RUN_STATUS_BUSY` / `WAITING_FOR_USER` 等运行态并在携带有效待确认交互时向旧版客户端归一化状态，避免未升级 App 的旧版 iOS 误清空确认卡。
- **修复远程批准内置浏览器网页文件上传（`browser_upload`）权限后上游仍报无权限（Go 网关）**：
  - 修复 `HandleCascadeInteraction` 在批准 `permission` 交互时无条件回传 `editedTarget` 导致上游 Antigravity 拒绝（`browser file uploads do not support edited targets` / `BLOCKED / UPLOAD_PERMISSION_DENIED`）的问题，仅在显式编辑目标且上游允许时携带 `editedTarget`；
  - 完善 `PERMISSION_SCOPE_UNSPECIFIED`、`PERSIST_SUGGESTION_TYPE_BLOCKED` 与 `browser_upload:` / `browser_venue:` 作用域过滤与提交钳制，并修复审批预览折叠 `https://` 为 `https:/` 的路径显示问题。
- **隐藏桌面端一次性 CLI 与隐藏后台任务会话（Go 网关 / Hub，#216）**：
  - 精准识别并过滤桌面端一次性 CLI 调用与隐藏任务，避免无关的临时后台记录污染桌面端、Hub 聚合视图与移动端会话列表。
- **修复全端漫游草稿 `@` 上下文引用解析与标题清洗（Go / 桌面端 / iOS / Android / Web，#217）**：
  - 解析漫游草稿中的 `contextScopeItemMention` 引用节点，自动清洗原始序列化草稿标题，避免移动端与网页端列表出现原始 JSON/转义字符噪音。
- **新增可选富文本任务完成推送预览（`MGY_PUSH_RICH_COMPLETION`）与多端推送加固（Go 网关 / Hub / 20 语种，#215，感谢 `@enjiew`）**：
  - 支持开启 `MGY_PUSH_RICH_COMPLETION` 在任务完成通知中附带正文摘要预览，内置 P0/P1/P2 分级敏感信息脱敏与 Markdown 清理；
  - 补齐虚拟 CLI 节点中继透传与 FCM 20 语种副标题本地化。
- **Apple Watch 表盘双窗口额度与实时活动直达手表端（watchOS / iOS，#200）**：
  - 表盘复杂功能支持同时展示 5h 与 7d 双窗口额度，支持从实时活动直接唤起原生 Apple Watch 应用。

### 📋 包含 `v1.3.9-beta.1` ~ `beta.6` 已引入的累计更新（较 `v1.3.8` 正式版）

- **iOS 超长对话 Push 零卡顿（#213）**、**文件夹排序防自动回退与演示路径清理（#212）**、**桌面 `.pbtxt` 标题翻译竞态自愈（#214）**、**Cockpit 直连切号 / Unified 会话保护 / 回环 CDP 参数保留（#211）**、**Android `SidecarBrowserSheet` 全面屏避让**、**iOS `McpSkillsSheet` 顶部留白修复** 与 **Tasks 精简**；
- **Antigravity `2.43.0` 全面适配**、**全端 20 语种统一本地化与 RTL 精修**、**全链路静默 `/compact` 完成通知**、**桌面等待页防闪烁与「启动 Antigravity」按钮（#208）**、**`mgy cockpit remove` 与英文 CLI 向导（#209 / #210）**；
- **Apple Watch 零配对 iPhone 伴侣模式、原生 watchOS 独立端、多账号总览、20 语种本地化与 watchOS APNs（#200）**；
- **7 款可自定义用户消息气泡配色方案（#206）**、**SF Symbols Style-C 文件图标统一**、**消除 iOS 误报 `(VPN)`**、**后台完成推送愈合** 与 **双数据目录重命名自驱逐修复（#207）**；
- **Localhost 前端开发预览与网页元素拾取器**、**iOS 跨段自由划词**、**Android 原生选字栏引用/侧边追问**、**原生有道智云文本翻译 API（#205）**、**可选远程优雅停止 Antigravity（#203）**、**官方多架构 `mgy-relay` GHCR 镜像（#204）**、**免打扰时段**、**Auto-Compact**、**GitHub Actions CI 进度卡片**、**`/generative_ui`** 与 **Gemini Helium 适配**。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.3.9-beta.7`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.7`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.3.9-beta.7`（`versionCode 107`）
- **iOS / watchOS**：`1.3.9`（Build `137`，`MGYReleaseVersion = 1.3.9-beta.7`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v240`

---

## 🇺🇸 English Release Notes

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.3.9` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.3.9-beta.7`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.3.9-beta.7.apk` below (same private release signing key, `versionCode=107`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.3.9 Build 137`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (includes dual 5h/7d Watch complications, Live Activity Watch app launch, and full APNs push), or sideload `Multigravity-v1.3.9-beta.7-unsigned.ipa` below.

### ✨ Highlights & Fixes New in `v1.3.9-beta.7`

- **Bubble Waiting Subagent Permission Cards, Cover All 18 Upstream Interaction Types & Fix Legacy Client Compatibility (Go Gateway / Notifier / Web)**:
  - Bubbles pending approval prompts from waiting subagents (Browser / `invoke_subagent` / Swarm) onto the parent conversation and background Watcher, fixing missing push notifications and hidden mobile confirmation cards while transparently routing approvals from older mobile clients;
  - Adds support for all 11 remaining Antigravity 2.43.0 `RequestedInteraction` variants (`sendCommandInput`, `openBrowserUrl`, `browserAction`, `executeBrowserJavascript`, `deploy`, etc.), ignores empty `{}` shells, and hashes interaction contents into stream/delta fingerprints;
  - Handles `CASCADE_RUN_STATUS_BUSY` / `WAITING_FOR_USER` and normalizes active interaction status on the gateway so older iOS clients (`1.3.8` / `1.3.9`) still display and submit approval cards without needing an app update.
- **Fix Built-In Browser File Upload (`browser_upload`) Permission Approvals Rejected Upstream (Go Gateway)**:
  - Fixed `HandleCascadeInteraction` unconditionally sending `editedTarget` on `permission` approvals, which caused upstream Antigravity to reject built-in browser uploads with `browser file uploads do not support edited targets` (`BLOCKED / UPLOAD_PERMISSION_DENIED`); `editedTarget` is now forwarded only when explicitly edited and allowed by upstream.
  - Hardened scope filtering and submission clamping for `PERMISSION_SCOPE_UNSPECIFIED`, `PERSIST_SUGGESTION_TYPE_BLOCKED`, `browser_upload:`, and `browser_venue:` prompts, and prevented approval preview path cleaning from collapsing `https://` into `https:/`.
- **Hide One-Shot CLI & Hidden Tasks from Conversation Lists (Go Gateway / Hub, #216)**:
  - Accurately detects and filters ephemeral one-shot CLI invocations and hidden background tasks across Desktop, Hub aggregation, and mobile conversation lists.
- **Resolve `contextScopeItemMention` Nodes & Sanitize Draft Titles (Go / Desktop / iOS / Android / Web, #217)**:
  - Resolves `@` context scope item mention nodes in roaming drafts and sanitizes raw serialized draft titles across all platforms so lists stay clean and human-readable.
- **Opt-In Rich Completion Push Previews (`MGY_PUSH_RICH_COMPLETION`) & Push Hardening (Go Gateway / Hub / 20 Locales, #215, thanks `@enjiew`)**:
  - Adds opt-in rich task completion push previews with P0/P1/P2 secret redaction and Markdown cleanup, plus virtual CLI node relay forwarding and 20-locale FCM subtitle localization.
- **Apple Watch Dual 5h/7d Complications & Live Activity App Launch (watchOS / iOS, #200)**:
  - Displays dual 5h/7d quota windows directly on watch face complications and launches the native Watch app from Live Activities.

### 📋 Cumulative `v1.3.9-beta.1` – `beta.6` Changes Included (Since `v1.3.8` Stable)

- **Stall-free iOS long-conversation push transitions (#213)**, **folder sort revert & leaked demo path fix (#212)**, **self-healing `.pbtxt` auto-title translation (#214)**, **Cockpit direct switch / Unified session preservation / loopback CDP relaunch (#211)**, **Android `SidecarBrowserSheet` edge-to-edge inset fix**, **iOS `McpSkillsSheet` layout fix**, and **Tasks tab cleanup**;
- **Antigravity `2.43.0` parity**, **unified 20-locale catalogs & RTL polish**, **silent `/compact` completion alerts**, **flicker-free desktop waiting screen with "Start Antigravity" (#208)**, and **`mgy cockpit remove` / English CLI wizards (#209 / #210)**;
- **Apple Watch zero-pairing iPhone companion mode, standalone watchOS app, multi-account overview, 20-locale localization & watchOS APNs (#200)**;
- **7 customizable user message bubble color presets (#206)**, **SF Symbols Style-C file icons**, **iOS false-positive `(VPN)` fix**, **stuck `RUNNING` push reconciliation**, and **dual data-dir rename self-eviction fix (#207)**;
- **Localhost dev-preview proxy & Web Element Picker**, **iOS cross-paragraph inline selection**, **Android Quote / Side Question toolbar**, **native Youdao Cloud translation API (#205)**, **opt-in graceful remote Antigravity stop (#203)**, **official multi-arch `mgy-relay` GHCR image (#204)**, **Quiet Hours**, **Auto-Compact**, **GitHub Actions CI cards**, **`/generative_ui`**, and **Gemini Helium parity**.

### 📦 Version Alignment

- **Gateway `mgy`**: `1.3.9-beta.7`
- **Self-Hosted Relay Image**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.3.9-beta.7` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.3.9-beta.7` (`versionCode 107`)
- **iOS / watchOS**: `1.3.9` (Build `137`, `MGYReleaseVersion = 1.3.9-beta.7`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v240`
