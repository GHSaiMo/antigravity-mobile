> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.1-beta.3`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.1-beta.3`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.1-beta.3.apk`（`versionCode=129`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.1 Build 165`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.1-beta.3`）

### 🔥 本次 `v1.4.1-beta.3` 核心新增与修复（较 `v1.4.1-beta.2`）

- **修复 iOS 18.5 打开/新建对话栈溢出闪退与长气泡状态栏回顶抖动（iOS）**：
  - 将 `ChatView`、`ChatView+Content`、`ConversationListView` 与兼容修饰器链重构为非泛型具体 `View` / `ViewModifier`，彻底根治 iOS 18.5 主线程 `TypeDecoder` 递归栈溢出闪退，同时加固 POSIX 信号备用栈与 MetricKit 崩溃摘要采集；
  - 修复展开长气泡时点按状态栏回顶触发的闪烁与底部回弹。
- **修复会话列表补全超时悬挂与网关更新检查超时边界（Go 网关 / iOS）**：
  - 会话列表元信息补全超时明确返回 `504`（不再静默挂起或吐残缺空状态），SQLite `singleflight` 尊重请求 `ctx` 取消，并收紧网关自更新检查耗时边界。
- **可自定义 3 槽位首页底部栏（iPhone & iPad 分栏）+ 全局 MCP App 直达入口与 20 语种「独立对话」统一（iOS / Android / Web / 网关，`#301`）**：
  - iPhone 与 iPad 分栏侧栏统一支持 **可自定义 3 槽位首页底部栏**，支持把指定全局 MCP App / 插件面板直接挂载到底栏一步打开，提供即时上滑选择器，并将首页右上角严格保持为单个 `+` 无多余融合控件；
  - 新增 **首页图标主题切换（靛蓝 / 单色）**，保持底部「新对话」胶囊严格单行展示，并修复底部菜单外层玻璃容器导致的底部对话行点击死区；
  - 全端 20 语种与 40 份本地手势指南统一将分散的「纯对话 / 独立会话」文案规范为 **「独立对话 / Standalone Chat」**；
  - 手动打开的本地开发预览端口在持续监听期间支持持久留存，免重复手填端口。
- **Android 系统通知提示音选择与系统通知设置快捷入口（Android）**：
  - 通知提示音设置新增系统提示音选择器与一键直达系统通知渠道设置入口，适配 20 语种本地化。
- **iOS 听写体验三连升级（iOS，`#304`）**：
  - 实时听写预览超过 3 行时自动滚动展示最新语音内容（不再截断为 `...`）；
  - 分段追加录音时保持输入框已有草稿可见，不再遮挡前文；
  - 常驻麦克风按钮新增 **轻点直接进入锁定录音**，单手口述更省力。
- **修复上游退避重试期间提前误判失败并误推通知（Go 网关 / 通知器）**：
  - 当 Antigravity 遇到偶发网络抖动触发自动退避重试（如 `retrying in 4s`）时，不再提前把会话判为终态 `FAILED`、跳过排队消息或秒推「任务执行失败」通知，避免误判后手动重发撞车。
- **修复自定义 Agent 顶层对话在实时列表被误判为子代理而隐藏（Go 网关 / Hub，`#308`）**：
  - 兼容 Antigravity `2.43+` 实时 `GetAllCascadeTrajectories` 省略 `agentScript.mainAgent` 布尔标记的行为，仅在显式标为 `hidden`/`subagent` 或 SQLite 原生元数据确认为子代理脚本时才过滤，并对下发给移动/Web 端的可见摘要自动剥离 `agentScript`，同步补齐离线 SQLite 兜底标记。
- **编排卡片与子智能体详情半屏补齐动态翻译与术语统一（Android / iOS / Web / 网关，`#306`）**：
  - 为对话内编排卡片与子智能体详情半屏完整接入 AI 动态翻译并与概览面板共享缓存桶，全端 20 语种统一「子智能体」术语。
- **配额页未授权备用号过滤与 Free 账号假 Claude 占位移除（Go 网关 / iOS / Android / Web，`#307`）**：
  - 自动过滤 Cockpit Tools 中处于 `pending_oauth` / 不可切换状态的备用账号并加固切号保护，杜绝未授权账号误显 100% 就绪；
  - 移除 Free 账号虚假的 Claude 每周配额占位，改为全宽渲染 Gemini 每周配额卡片。
- **CAD 与非光栅 `image/*` 文件保持二进制普通附件传输（Android / Web / iOS / 网关）**：
  - 规范化 Android 分享、`MultigravityFileProvider` MIME 映射与 MediaStore 下载路由，并收紧四端光栅图片白名单，确保 `.dwg` / `.dxf`（CAD）、`.svg`、`.psd` 等文件不再被误判为损坏图片或归入相册。
- **全端安全、稳定性与性能深度加固（Web SW `v272` / iOS / Android / Go）**：
  - 集中落地 16 项跨端安全与性能修复：E2EE 公钥钉扎与凭证脱敏、剪贴板敏感过期保护、定时发送时钟竞态与持久化离锁、音视频/连接句柄泄漏修复、Web 表格滚动批量读写与 `ResizeObserver` 脱离清理等。

> 同步完整包含 `v1.4.1-beta.1`–`beta.2` 全量更新（全端长按发送滑选菜单 `#319`、Antigravity 原生听写透传语言提示 `#305`、Web 长对话滚动跳动根治 `#303`、`/gateway/status` 4s+ 阻塞与对话重入 10s+ 卡顿根治、按主机归属的手机端委派签发配对码、空白新对话定时发送 `#292`、斜杠命令与技能工作区隔离 `#299`、Windows WMI 风暴修复 `#281/#282/#297` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.1-beta.3`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.3`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.1-beta.3`（`versionCode 129`）
- **iOS / watchOS**：`1.4.1`（Build `165`，`MGYReleaseVersion = 1.4.1-beta.3`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v272`

---

## 🇺🇸 English Release Notes (`v1.4.1-beta.3`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.1-beta.3`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.1-beta.3.apk` (`versionCode=129`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.1 Build 165`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.1-beta.3` (since `v1.4.1-beta.2`)

- **Fixed iOS 18.5 Stack-Overflow Crash & Status-Bar Scroll-to-Top Snap-Back (iOS)**:
  - Flattened `ChatView`, `ChatView+Content`, `ConversationListView`, and compatibility SwiftUI view modifier chains into concrete non-generic types to eliminate main-thread `TypeDecoder` stack overflow crashes when opening or creating chats on iOS 18.5, and hardened `DiagnosticLogStore` with `sigaltstack` + richer MetricKit crash summaries;
  - Fixed status-bar scroll-to-top flicker and bottom snap-back when long message bubbles are expanded.
- **Bounded List Enrichment Timeouts, SQLite Singleflight Context Cancellation & Update Checks (Gateway / iOS)**:
  - Return HTTP `504` on conversation list enrichment timeouts instead of hanging or serving misleading partial state, honor request `ctx` cancellation inside SQLite singleflight lookups, and bound gateway self-update checks.
- **Customizable 3-Slot Home Bottom Bar (iPhone & iPad Split Sidebar), Global MCP App Shortcuts & 20-Locale "Standalone Chat" Alignment (iOS / Android / Web / Gateway, `#301`)**:
  - Added customizable 3-slot Home bottom bar support across both iPhone and iPad split sidebar (iOS 26+), with direct entrypoints for global MCP Apps / plugin panels, instant slide-up picker, and a strictly clean single `+` top-right button;
  - Added a **Home Icon Theme** switcher (Indigo / Monochrome) in Settings → Appearance & Style, kept the bottom `New Chat` capsule strictly single-line, and fixed an overlapping bottom-row tap dead zone around Home bottom bar menus;
  - Unified previously fragmented "Pure Chat / Standalone Chats" terminology to canonical **Standalone Chat** across all 20 locales and all 40 localized gesture guides;
  - Persisted manually opened dev-preview ports across sessions while they remain listening.
- **Android System Notification Sound Picker & Notification Settings Shortcut (Android)**:
  - Added a system notification sound picker and direct system notification settings shortcut with full 20-locale localization.
- **iOS Dictation UX Upgrades (`#304`)**:
  - Live dictation preview now auto-scrolls to keep the newest spoken lines visible instead of truncating at 3 lines;
  - Existing draft text stays visible while appending a new dictation recording;
  - Single-tapping the Always-On Mic button now starts locked recording immediately without holding.
- **Prevented Premature `FAILED` Alerts During Upstream Network Backoff Retries (Gateway / Notifier)**:
  - Fixed an issue where transient upstream network retries (`retrying in 4s`) triggered premature `FAILED` status, skipped queued prompts, and sent false failure push notifications before the automatic retry succeeded.
- **Kept Top-Level Custom-Agent Conversations Visible When Live RPC Omits `agentScript.mainAgent` (Gateway / Hub, `#308`)**:
  - Updated live `agentScript` classification across proxy and Hub to hide only explicit `hidden`/`subagent` scripts while preserving SQLite `AgentScriptItem` hints as a backstop for genuine subagents, stripping non-subagent `agentScript` from outbound client summaries, and marking offline SQLite subagent fallbacks explicitly.
- **Dynamic Translation for Workflow Cards & Subagent Detail Sheets (`#306`)**:
  - Wired dynamic AI translation into inline workflow cards and subagent detail bottom sheets across Android, iOS, Web, and Gateway, sharing the title/subagent cache bucket and unifying terminology across 20 locales.
- **Quota Accuracy: Pending-OAuth Backup Filter & Free-Tier Claude Placeholder Fix (`#307`)**:
  - Filtered `pending_oauth` and unswitchable Cockpit Tools backups from the quota list with switch guards so unauthorized accounts no longer display fake 100% readiness;
  - Removed the fake Free-tier Claude weekly quota placeholder and rendered a full-width Gemini Weekly card instead.
- **Keep CAD & Non-Raster `image/*` Files as Binary Attachments (Android / Web / iOS / Gateway)**:
  - Normalized Android share, `MultigravityFileProvider` MIME resolution, MediaStore download routing, and cross-platform raster allowlists so `.dwg`, `.dxf`, `.svg`, and `.psd` files are never misclassified as broken images.
- **Full-Stack Security, Reliability & Performance Hardening (Web SW `v272` / iOS / Android / Go)**:
  - Landed 16 cross-platform hardening commits covering E2EE key pinning & secret redaction, expiring local-only clipboard guards, scheduled prompt clock-race & off-lock persistence fixes, audio/connection leak fixes, and batched Web table scroll / `ResizeObserver` cleanup.

> Includes all cumulative changes from `v1.4.1-beta.1`–`beta.2` (unified long-press Send slide picker `#319`, language hints for native dictation `#305`, Web long-chat scroll jump fix `#303`, `/gateway/status` 4s+ stall & 10s+ chat re-entry fix, per-host mobile-delegated pairing, Scheduled Send for new chats `#292`, workspace-scoped slash commands `#299`, and Windows WMI storm fixes `#281/#282/#297`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.1-beta.3`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.3` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.1-beta.3` (`versionCode 129`)
- **iOS / watchOS**: `1.4.1` (Build `165`, `MGYReleaseVersion = 1.4.1-beta.3`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v272`
