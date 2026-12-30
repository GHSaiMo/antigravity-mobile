> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.1-beta.2`**
>
> - **滚动测试通道** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 与正式版分开发布，实际下载项以当次 Assets 为准。
> - **独立版网关** · `mgy update --beta` 选择测试版。等更新的正式版发布后再用 `mgy update`，不会自动降级。Homebrew 用户用 `brew upgrade mgy` 获取正式版。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.1-beta.2`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android Direct** · `Multigravity-v1.4.1-beta.2.apk`（`versionCode=127`）适用于 Direct，覆盖安装需签名一致且版本号允许。Google Play 版由商店更新。
> - **iOS / watchOS（`1.4.1 Build 162`）** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) 以测试组实际可见构建为准。仅当 Beta 的 Assets 列出 `*-unsigned.ipa` 时才有自签包，自签版无官方 APNs 和远程实时活动更新。

---

## 🇨🇳 简体中文测试说明（`v1.4.1-beta.2`）

### 🔥 本次 `v1.4.1-beta.2` 核心新增与修复（较 `v1.4.1-beta.1`）

- **全端统一长按发送滑选菜单（iOS / Android / Web，`#319`）**：
  - 将原先仅在任务运行中生效的长按切换升级为全端统一的 **220ms 长按发送滑选菜单**（Web 桌面端同步支持右键触发，覆盖经典/悬浮/全屏输入框），固定三档顺序：**立即发送（琥珀） / 排队发送（靛蓝） / 定时发送（青绿）**；支持按住一气呵成滑选松手、原地轻放切点选、移出取消与 20 语种 RTL 锚定。
- **iOS 首页底部栏重构与单手体验升级（iOS，`#301`）**：
  - 重构首页底部栏为居中「新对话」胶囊与最小化搜索入口，整理为 4 组快捷视图菜单，并新增 **「上次使用的纯对话（Last Used Pure Chat）」** 快捷返回。
- **iOS 三档听写模式解耦 + Telegram 式常驻麦克风手势（iOS，`#304`）**：
  - 将听写入口与实时语音通话模式解耦，提供 3 档听写模式、常驻麦克风的按住/上滑锁定/左滑取消手势，并新增 `action=dictate` 快捷直达入口。
- **Antigravity 原生听写透传语言提示（Go 网关 / iOS / Android / Web / 桌面端，`#305`）**：
  - 原生 `StreamAudioTranscription` 现已透传选定语言提示（`languageCodes` BCP-47 规范化，最多 4 个标签 + `languageCodesExplicit=true`），未设置时自动回退桌面端 `userSettings.dictationLanguages` 并支持显式 `auto` 退出；对旧版 `language_server` 自动兼容重试；四端原生听写与自定义 OpenAI 兼容 STT 共用既有语言提示项且互不覆盖。
- **Web PWA 长对话滚轮与滚动条跳动根治（Web，`#303`，SW `v269`）**：
  - 恢复 `.messages-container` 原生 `overflow-anchor: auto` 并移除历史 `.message-row` 的 `content-visibility: auto`，彻底消除长对话上下拖动滚动条或滚轮浏览时的画面漂移与跳动。
- **链路自检 4s+ 阻塞与对话重入 10s+ 卡顿根治（Go 网关 / 中继 / Hub / iOS）**：
  - 修复 `/gateway/status` 固定耗时 4s+ 阻塞、中继流槽健康判定与 iOS 对话页退出重进挂起 10s+ 的根因，显著提升切回会话与状态刷新响应速度。
- **移动端委派配对按主机归属完善 + iOS 空白会话定时发送与插件市场修复**：
  - 移动端委派签发一次性配对码改为按主机挂载，并在次级受邀设备上自动隐藏再签发入口，彻底收口手机端免电脑远程签发配对码闭环；
  - 修复 iOS 空白/草稿新对话中无法直接弹出定时发送面板的问题（`#292` 跟进）；
  - 修复网关插件市场精选列表返空时未回退搜索的问题，并在 iOS 插件市场补齐 20 语种空态与报错提示。

> 同步完整包含 `v1.4.1-beta.1` 全量更新（手机端委派签发一次性配对码、空白新对话定时发送 `#292`、多账号按套餐档位汇总 5h/周剩余额度 `#287/#294`、iOS 待处理一键全部已读 `#289/#300`、本地跨会话 `mgy send` `#293/#295`、公式选区复制原始 LaTeX、斜杠命令与技能按工作区精准隔离 `#299`、Windows WMI 进程风暴修复 `#281/#282/#297`、跨会话文件 404 修复 `#296`、Ultra Orchestrator 模型兜底、短窗口 TPS 尖峰过滤及 iOS 首行中文裁切修复 `#284` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.1-beta.2`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.2`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.1-beta.2`（`versionCode 127`）
- **iOS / watchOS**：`1.4.1`（Build `162`，`MGYReleaseVersion = 1.4.1-beta.2`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v269`

---

## 🇺🇸 English Release Notes (`v1.4.1-beta.2`)

> - **Rolling channel** · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) is published separately from Stable. Check Assets for the files included in each build.
> - **Standalone gateway** · `mgy update --beta` selects Beta. Run `mgy update` once a newer stable build ships. It will not downgrade. Homebrew users get Stable with `brew upgrade mgy`.
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.1-beta.2`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android Direct** · `Multigravity-v1.4.1-beta.2.apk` (`versionCode=127`) can update compatible Direct installations subject to signature and version-code checks. Update the Google Play package through the store.
> - **iOS / watchOS (`1.4.1 Build 162`)** · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) availability depends on your group. Self-sign only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs notifications and remote Live Activity updates.

### 🔥 What's New & Fixed in `v1.4.1-beta.2` (since `v1.4.1-beta.1`)

- **Unified Long-Press Send Slide Picker Across iOS, Android & Web (`#319`)**:
  - Replaced the busy-only hold-to-invert send gesture with a unified **220ms long-press slide picker** (plus desktop right-click on Web) across classic, floating, and fullscreen composers with a consistent 3-row order: **Send Now (amber) / Queue Send (indigo) / Scheduled Send (teal)** — supporting one-motion slide-and-release, tap-mode fallback, drag-out cancel, and 20-locale RTL anchoring.
- **iOS Home Bottom Bar Refactor & One-Handed UX (`#301`)**:
  - Refactored the Home bottom bar with a centered **New Chat** capsule, minimized search, a cleaner 4-group view menu, and **Last Used Pure Chat** quick resume.
- **iOS 3-Way Dictation Mode & Telegram-Style Always-On Mic Gestures (`#304`)**:
  - Decoupled dictation from Real-Time Voice Mode with a 3-way dictation selector, Telegram-style always-on microphone gestures (hold / lock / cancel), and an `action=dictate` shortcut.
- **Language Hints for Antigravity Native Dictation (Gateway / iOS / Android / Web / Desktop, `#305`)**:
  - Forwarded normalized BCP-47 `languageCodes` (up to 4 tags) and `languageCodesExplicit=true` on native `StreamAudioTranscription` requests, falling back to Antigravity Desktop `userSettings.dictationLanguages` when unset, supporting explicit `auto` opt-out, gracefully retrying against older `language_server` builds, and sharing the existing Language Hint field cleanly across native and custom STT modes.
- **Eliminated Long-Chat Scroll Jumping on Web PWA (`#303`, SW `v269`)**:
  - Restored native `overflow-anchor: auto` on `.messages-container` and removed `content-visibility: auto` from historical `.message-row` items so wheel scrolling and scrollbar dragging stay rock-solid in long conversations.
- **Eliminated `/gateway/status` 4s+ Stalls & 10s+ Chat Re-Entry Hangs (Gateway / Relay / Hub / iOS)**:
  - Fixed the 4s+ `/gateway/status` probe stall, relay stream-slot health checks, and 10s+ iOS chat re-entry hangs for noticeably snappier reconnection and chat switching.
- **Per-Host Delegated Pairing Polish, iOS Draft Scheduled-Send Fix & Marketplace Fallback**:
  - Scoped mobile-delegated one-time pairing per paired host and hid re-issuance on secondary delegated devices;
  - Fixed opening the Scheduled Prompt composer inside new/draft chats on iOS (`#292` follow-up);
  - Added automatic search fallback when the featured Marketplace feed returns empty and surfaced localized empty/error states in iOS Marketplace across 20 locales.

> Includes all cumulative changes from `v1.4.1-beta.1` (mobile-delegated one-time pairing QR/link, Scheduled Send for new chats `#292`, tier-grouped multi-account 5h/weekly quota summary `#287/#294`, iOS inline pending Mark All Read `#289/#300`, local `mgy send` `#293/#295`, raw LaTeX copy, workspace-scoped slash commands & skills `#299`, Windows WMI CPU storm fix `#281/#282/#297`, cross-session file 404 fix `#296`, Ultra Orchestrator anchor rescue, short-window TPS spike filtering, and iOS first-line CJK clipping fix `#284`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.1-beta.2`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.1-beta.2` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.1-beta.2` (`versionCode 127`)
- **iOS / watchOS**: `1.4.1` (Build `162`, `MGYReleaseVersion = 1.4.1-beta.2`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v269`
