> 🧪 **常驻测试版通道 / Rolling Beta Channel — `v1.4.0-beta.2`**
>
> - **永久测试通道地址**：[`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)（与正式版 `/releases/latest`、Homebrew Tap、WinGet 及正式版应用内更新**100% 物理隔离**）。
> - **电脑端网关升级命令**：`mgy update --beta`（待后续 `v1.4.0` 正式版发布后执行 `mgy update` 即可无缝切回正式版）。
> - **自建多架构中继镜像**：`ghcr.io/ghsaimo/mgy-relay:beta`（或 `:v1.4.0-beta.2`，`linux/amd64` + `linux/arm64`，与 `:latest` 完全隔离）。
> - **Android 测试版**：下载下方 `Multigravity-v1.4.0-beta.2.apk`（`versionCode=111`，沿用私有固定正式签名，可直接覆盖升级；测试版在应用内自动追踪后续滚动测试版，正式版发布后自动切回正式通道）。
> - **iOS / watchOS 测试版（`1.4.0 Build 144`）**：推荐直接加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**（`1.4.0` 外部免审快车道已解锁，秒推至公测），亦可下载下方 `Multigravity-v1.4.0-beta.2-unsigned.ipa` 自签。

---

## 🇨🇳 简体中文测试说明（`v1.4.0-beta.2`）

### 🔥 本次 `v1.4.0-beta.2` 核心新增与修复（较 `v1.4.0-beta.1`）

- **iOS 18+ 锁屏与控制中心快捷控件（iOS，`#232`）**：
  - 原生新增 iOS 18+ 锁屏与控制中心（Control Center）控件，支持 `?gw=` 目标宿主机深链路由与多宿主机直达；同步修复 iPad 与紧凑尺寸小组件按 `displaySize` 自适应排版及 ExtraLarge 面板折叠问题。
- **三端首页快捷视图左移、项目聚合开关与额度栏长按菜单（iOS / Android / Web）**：
  - 将底部搜索栏快捷视图菜单按钮统一左移（iOS 26+ 双玻璃胶囊同步适配），在 iOS / Android 补齐「项目聚合」与「悬浮快捷新建按钮」开关，并恢复顶部额度栏长按快捷菜单（支持宿主机首页标题常驻切换与额度进度线开关）；
  - 官网手势指南升级为离线缓存优先、无感秒开；双端新手引导垂直间距按视觉光学居中微调。
- **iOS 语音听写与实时通话音频会话加固（iOS）**：
  - 新增 `AVAudioSession` 逐级回退阶梯、音频路由稳定重试与多声道下混（multi-channel downmix），大幅提升蓝牙耳机/外接麦克风等复杂音频场景下的语音听写与语音通话稳定性。
- **Apple Watch 独立端体验与防演示泄露修复（watchOS）**：
  - 新增可读会话上下文视图，并修复正式生产环境下演示数据意外泄露的问题。
- **Android 无障碍体验、实时通知终态同步与内存回收（Android / Go 网关，`#230` / `#231`）**：
  - 全面增强 TalkBack / 屏幕阅读器在核心控件、面板与聊天气泡中的无障碍朗读体验，修复气泡朗读裁切并暴露整条消息快捷操作（`#230`、`#231`）；
  - 跨后台与进程被杀场景同步 Android Live Updates 终态通知，彻底防止残留卡片；自动回收闲置 Mermaid WebView 释放内存。
- **全栈安全加固、性能提速与多租户中继升级（Go 网关 / Hub / Relay / Web，`#224`–`#229`、`#234`）**：
  - **`mgy-relay` v1.3.0 多租户隔离（`#234`）**：支持多租户隔离、按租户 SNI 证书、`SIGHUP` 热重载及只验签备用密钥 + `401` 响应式池刷新；
  - **全链路安全审计闭环**：集中加固 Auth/E2EE/Hub/Proxy/Relay/Web 的 SSRF、WS/RPC 主机策略、OAuth state、SVG CSS 逃逸、Markdown 哨兵注入、Unix TOCTOU 与 FFmpeg/ZIP 边界限制；
  - **核心热路径提速与并发修复**：`LocalizeMainJS` 提速 8.6 倍，优化 Swarm `304` 快路径与纯 Go SQLite 过滤；修复 UTF-8 产物标题截断乱码与嵌入 URI 解码，合并 `#224`–`#229` 并发竞态、Windows 日志轮转与推送通知竞态修复；
  - **陈旧会话误告警、灵动岛残留轮询与进程识别补强（`#235`）**：堵住基线/过期历史会话误触发告警、灵动岛 `ExistingOnly` 经 Hub 转发误升格 Push-to-Start 及超 12h 僵尸会话重复轮询边界；排除 `agy --hub` 误判为独立 CLI 进程（含 Windows/POSIX 进程识别）；精简桌面端 18 语种 l10n 冗余词库、对齐 6 开关设置弹窗并过滤 Swarm 翻译噪音。

> 同步完整包含 `v1.4.0-beta.1` 全量更新（灵动岛僵尸卡片根治 `#222`、通知/灵动岛权限同步 `#220`、长对话扩窗贴底 `#221` 与长富文本防栈溢出、下拉刷新彩虹「M」修复 `#219`、Option A+ 新手引导、智能翻译覆盖 `/btw` `#223` 等）。

### 📦 全端版本对照

- **桌面/服务端网关 `mgy`**：`1.4.0-beta.2`
- **自建中继镜像 `mgy-relay`**：`ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.2`（`linux/amd64` + `linux/arm64`）
- **Android**：`1.4.0-beta.2`（`versionCode 111`）
- **iOS / watchOS**：`1.4.0`（Build `144`，`MGYReleaseVersion = 1.4.0-beta.2`，最低支持 iOS 17.0 / watchOS 11.0）
- **Web / PWA**：Service Worker `v246`

---

## 🇺🇸 English Release Notes (`v1.4.0-beta.2`)

> - **Permanent Beta Channel**: [`releases/tag/beta`](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) — completely isolated from Stable (`/releases/latest`, Homebrew, WinGet, and stable in-app updaters).
> - **Gateway CLI**: run `mgy update --beta` (run `mgy update` once `v1.4.0` Stable ships to return seamlessly to Stable).
> - **Self-Hosted Relay Docker Image**: `ghcr.io/ghsaimo/mgy-relay:beta` (or `:v1.4.0-beta.2`, multi-arch `linux/amd64` + `linux/arm64`, isolated from `:latest`).
> - **Android**: install `Multigravity-v1.4.0-beta.2.apk` below (same private release signing key, `versionCode=111`; beta builds auto-track rolling betas in-app and return to Stable automatically).
> - **iOS / watchOS (`1.4.0 Build 144`)**: join **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** (`1.4.0` fast-track external testing unlocked), or sideload `Multigravity-v1.4.0-beta.2-unsigned.ipa` below.

### 🔥 What's New & Fixed in `v1.4.0-beta.2` (since `v1.4.0-beta.1`)

- **iOS 18+ Lock Screen & Control Center Controls (`#232`, iOS)**:
  - Added native iOS 18+ Lock Screen and Control Center controls with `?gw=` multi-host deep-link routing; adapted iPad & compact widget layouts to `displaySize` and fixed ExtraLarge pane collapse.
- **Home Quick-View Leading Layout, Project Aggregation & Quota Bar Long-Press Menu (iOS / Android / Web)**:
  - Moved the bottom quick-view menu button to the left of the search bar across all three platforms, added Project Aggregation and floating Quick New Chat toggles, restored quota bar long-press menus (with permanent language-neutral host-title toggle and quota pace marker), made embedded gesture guides cache-first, and optically balanced onboarding vertical spacing.
- **Hardened iOS Audio Session for Dictation & Voice Calls (iOS)**:
  - Added an `AVAudioSession` fallback ladder, route-settle retry, and multi-channel downmix for reliable voice dictation and live voice calls across Bluetooth and external microphones.
- **Apple Watch Session Context & Production Guard (watchOS)**:
  - Added a readable session context view on watchOS and eliminated demo data leaks in production builds.
- **Android Accessibility (`#230`, `#231`), Live Updates End-State Sync & Memory Reclamation (Android / Gateway)**:
  - Improved TalkBack / screen-reader accessibility across core controls, panels, and chat bubbles with whole-message actions (`#230`, `#231`);
  - Synced Android Live Updates end-states across backgrounding and process death, and reclaimed idle Mermaid WebViews to reduce memory footprint.
- **Full-Stack Security Hardening, Performance Gains & Multi-Tenant Relay v1.3.0 (Gateway / Hub / Relay / Web, `#224`–`#229`, `#234`)**:
  - **`mgy-relay` v1.3.0 Multi-Tenant Isolation (`#234`)**: Added multi-tenant isolation, per-tenant SNI certs, `SIGHUP` hot-reload, verify-only extra signing secrets, and reactive `401` pool refresh;
  - **Comprehensive Security Audit Fixes**: Hardened SSRF, WS/RPC host policies, OAuth callback state, SVG CSS escape guards, Markdown sentinel protection, Unix no-follow TOCTOU, and FFmpeg/ZIP bounds across Auth/E2EE/Hub/Proxy/Relay/Web;
  - **Performance & Concurrency Fixes**: Sped up `LocalizeMainJS` 8.6x, optimized Swarm `304` fast path and pure-Go SQLite filtering, fixed UTF-8 artifact title slicing mojibake and embed URI decoding, and resolved concurrency/notifier/Windows log-rotation fixes (`#224`–`#229`);
  - **Stale-Session Notification, Live Activity & Process-Classification Hardening (`#235`)**: Closed residual stale-session alert, Hub `ExistingOnly` Live Activity push-to-start, and >12h zombie polling edge cases; excluded `agy --hub` from CLI process classification across POSIX/Windows; slimmed 18-locale desktop l10n dictionaries, aligned the 6-toggle desktop settings modal, and filtered Swarm translation noise.

> Includes all cumulative changes from `v1.4.0-beta.1` (Live Activity zombie-card elimination `#222`, notification/LA permission sync `#220`, long-chat bottom pinning `#221`, balanced rich-text concat, pull-to-refresh "M" fix `#219`, Option A+ onboarding, and Smart Translation for `/btw` `#223`).

### 📦 Version Alignment

- **Gateway `mgy`**: `1.4.0-beta.2`
- **Self-Hosted Relay Docker**: `ghcr.io/ghsaimo/mgy-relay:beta` / `:v1.4.0-beta.2` (`linux/amd64` + `linux/arm64`)
- **Android**: `1.4.0-beta.2` (`versionCode 111`)
- **iOS / watchOS**: `1.4.0` (Build `144`, `MGYReleaseVersion = 1.4.0-beta.2`, iOS 17.0+ / watchOS 11.0+)
- **Web / PWA**: Service Worker `v246`
